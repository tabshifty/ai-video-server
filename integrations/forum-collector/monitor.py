"""新帖和历史补漏共享的持久化候选、检查和通知流程。"""
import json
import re
import time
import urllib.request
from datetime import datetime, timezone
from html import unescape
from pathlib import Path
from urllib.parse import parse_qs, urljoin, urlparse

import delivery
from runtime import API, MEDIA, STATE, config, log

MONITOR_STATE_PATH = STATE / 'sehuatang_forum95_monitor.json'
LAST_THREADS_PATH = STATE / 'sehuatang_forum95_last_threads.json'
BOARD = 'https://sehuatang.org/forum.php?mod=forumdisplay&fid=95&filter=author&orderby=dateline'
DISCOVER_PATH = '/api/v1/integrations/hermes/forum-posts/discover'
MAX_PROCESS_ITEMS = 8
MAX_FORUM_PAGES = 10
MONITOR_STATE_VERSION = 2
RESOURCE_RECHECK_DELAYS = (30 * 60, 60 * 60, 2 * 60 * 60, 6 * 60 * 60)
EXCLUDE_FIDS = {"143"}
EXCLUDE_KEYWORDS = ("求片问答悬赏区",)


POST_MESSAGE_RE = re.compile(r"""\bid=["']postmessage_\d+["']""", re.I)
ED2K_RE = re.compile(r"ed2k://\|file\|.*?\|/", re.I)
ATTACHMENT_HINT_RE = re.compile(
    r"(attachment\.php\?aid=\d+[^\s\]<>\"']*|"
    r"forum\.php\?mod=attachment[^\s\]<>\"']*)",
    re.I,
)
IMAGE_EXT_RE = re.compile(r"\.(?:jpg|jpeg|png|gif|webp|bmp|svg)(?:$|[?&#])", re.I)


def clean_snippet(value):
    return re.sub(r"\s+", " ", str(value or "")).strip()


def clean_title(title):
    title = re.sub(r"\s+-\s+综合讨论区\s+-\s+98堂.*$", "", title).strip()
    title = re.sub(r"\s+-\s+Powered by Discuz!\s*$", "", title).strip()
    return title


def title_expects_resources(title):
    normalized = str(title or "").casefold()
    return "115" in normalized or "ed2k" in normalized


def is_editing_placeholder_title(title):
    return clean_snippet(title) == "修改中请稍等"


def resource_recheck_delay(check_count):
    index = min(max(1, int(check_count)) - 1, len(RESOURCE_RECHECK_DELAYS) - 1)
    return RESOURCE_RECHECK_DELAYS[index]


def normalize_url(url):
    return str(url or "").split("#", 1)[0]


def query_value(url, name):
    values = parse_qs(urlparse(url).query).get(name)
    if values:
        return values[-1]
    match = re.search(rf"(?:^|[?&]){re.escape(name)}=([^&#]+)", url)
    return match.group(1) if match else ""


def thread_id(url):
    tid = query_value(url, "tid")
    if tid:
        return tid
    match = re.search(r"/thread-(\d+)-", str(url or ""))
    return match.group(1) if match else ""


def is_sehuatang_host(url):
    host = (urlparse(url).hostname or "").lower().rstrip(".")
    return host == "sehuatang.org" or host.endswith(".sehuatang.org") or host == "sehuatang.net" or host.endswith(".sehuatang.net")


def is_thread_url(url):
    return bool(thread_id(url)) and is_sehuatang_host(url)


def is_excluded(url, text=""):
    if query_value(url, "fid") in EXCLUDE_FIDS:
        return True
    return any(keyword in text for keyword in EXCLUDE_KEYWORDS)


def atomic_write(path, content):
    path.parent.mkdir(parents=True, exist_ok=True)
    temp_path = path.with_name(f".{path.name}.{Path.cwd().name}.tmp")
    temp_path.write_text(content, encoding="utf-8")
    temp_path.replace(path)


def normalize_string_list(value, field):
    if value is None:
        return []
    if not isinstance(value, list):
        raise ValueError(f"{field} must be an array")
    normalized = []
    for raw in value:
        if not isinstance(raw, str) or not raw.strip():
            raise ValueError(f"{field} contains an invalid value")
        normalized.append(raw.strip())
    return normalized[:100]


def normalize_prepared_item(value, candidate=None):
    if not isinstance(value, dict):
        raise ValueError("prepared item must be an object")
    candidate = candidate or {}
    tid = str(value.get("tid") or candidate.get("tid") or "").strip()
    title = str(value.get("title") or candidate.get("title") or "").strip()
    url = normalize_url(value.get("url") or candidate.get("url") or "")
    status = str(value.get("inspection_status") or "").strip()
    if not tid.isdigit() or not title or not is_thread_url(url):
        raise ValueError("prepared item identity is incomplete")
    if status not in {"inspected", "restricted", "failed"}:
        raise ValueError("prepared item inspection status is invalid")
    return {
        "key": f"tid:{tid}",
        "tid": tid,
        "title": title,
        "url": url,
        "snippet": str(value.get("snippet") or ""),
        "source": str(value.get("source") or "monitor-queue"),
        "ed2k": normalize_string_list(value.get("ed2k"), "ed2k"),
        "attachments": normalize_string_list(value.get("attachments"), "attachments"),
        "permission_note": str(value.get("permission_note") or ""),
        "inspection_status": status,
        "error_summary": str(value.get("error_summary") or "")[:4096],
        "preview_media": str(value.get("preview_media") or ""),
    }


def normalize_candidate(value):
    if not isinstance(value, dict):
        raise ValueError("candidate must be an object")
    entry = {
        "id": str(value.get("id") or "").strip(),
        "tid": str(value.get("tid") or "").strip(),
        "title": str(value.get("title") or "").strip(),
        "url": normalize_url(value.get("url") or ""),
        "attempts": max(0, int(value.get("attempts") or 0)),
        "resource_wait_started_at": max(0, int(value.get("resource_wait_started_at") or 0)),
        "resource_wait_checks": max(0, int(value.get("resource_wait_checks") or 0)),
        "resource_wait_until": max(0, int(value.get("resource_wait_until") or 0)),
        "editing_title_checks": max(0, int(value.get("editing_title_checks") or 0)),
        "prepared": None,
    }
    if not entry["tid"].isdigit() or not entry["title"] or not is_thread_url(entry["url"]):
        raise ValueError("candidate identity is incomplete")
    if value.get("prepared") is not None:
        entry["prepared"] = normalize_prepared_item(value["prepared"], entry)
    return entry


def merge_candidate_queue(existing, incoming):
    merged = []
    positions = {}
    for raw in [*existing, *incoming]:
        entry = normalize_candidate(raw)
        position = positions.get(entry["tid"])
        if position is None:
            positions[entry["tid"]] = len(merged)
            merged.append(entry)
            continue
        previous = merged[position]
        if not entry["id"]:
            entry["id"] = previous["id"]
        if previous.get("prepared") is not None and entry.get("prepared") is None:
            entry["prepared"] = previous["prepared"]
        entry["attempts"] = max(previous.get("attempts", 0), entry.get("attempts", 0))
        entry["resource_wait_started_at"] = max(
            previous.get("resource_wait_started_at", 0),
            entry.get("resource_wait_started_at", 0),
        )
        entry["resource_wait_checks"] = max(
            previous.get("resource_wait_checks", 0),
            entry.get("resource_wait_checks", 0),
        )
        entry["resource_wait_until"] = max(
            previous.get("resource_wait_until", 0),
            entry.get("resource_wait_until", 0),
        )
        entry["editing_title_checks"] = max(
            previous.get("editing_title_checks", 0),
            entry.get("editing_title_checks", 0),
        )
        merged[position] = entry
    return merged


def merge_notification_queue(existing, incoming):
    merged = []
    positions = {}
    for raw in [*existing, *incoming]:
        entry = normalize_prepared_item(raw)
        position = positions.get(entry["tid"])
        if position is None:
            positions[entry["tid"]] = len(merged)
            merged.append(entry)
        else:
            merged[position] = entry
    return merged


def empty_monitor_state():
    return {"version": MONITOR_STATE_VERSION, "candidates": [], "notifications": []}


def load_monitor_state():
    try:
        data = json.loads(MONITOR_STATE_PATH.read_text(encoding="utf-8"))
    except FileNotFoundError:
        return empty_monitor_state()
    except (json.JSONDecodeError, OSError) as exc:
        raise RuntimeError(f"monitor state is unreadable: {type(exc).__name__}") from exc
    if not isinstance(data, dict) or data.get("version") not in {1, MONITOR_STATE_VERSION}:
        raise RuntimeError("monitor state version is invalid")
    try:
        return {
            "version": MONITOR_STATE_VERSION,
            "candidates": merge_candidate_queue([], data.get("candidates") or []),
            "notifications": merge_notification_queue([], data.get("notifications") or []),
        }
    except (TypeError, ValueError) as exc:
        raise RuntimeError(f"monitor state content is invalid: {exc}") from exc


def save_monitor_state(state):
    if "save_cursor" in state:
        state["save_cursor"](state)
        return
    payload = {
        "version": MONITOR_STATE_VERSION,
        "candidates": merge_candidate_queue([], state.get("candidates") or []),
        "notifications": merge_notification_queue([], state.get("notifications") or []),
        "updated_at": int(time.time()),
    }
    atomic_write(MONITOR_STATE_PATH, json.dumps(payload, ensure_ascii=False, indent=2))
    state.update(payload)


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


def api_request(method, path, payload):
    token = config()['collect_token']
    request = urllib.request.Request(API + path, data=json.dumps(payload).encode(), method=method,
                                     headers={'Authorization': 'Bearer ' + token, 'Content-Type': 'application/json'})
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())
    with opener.open(request, timeout=20) as response:
        data = json.load(response)
        if response.status != 200 or data.get('code') != 0:
            raise RuntimeError('采集接口请求失败')
    return data['data']


def discover_forum_threads(threads):
    payload = {
        "mode": "normal",
        "source": "sehuatang",
        "board_key": "95",
        "observed_at": datetime.now(timezone.utc).isoformat(),
        "posts": [
            {"tid": item["tid"], "title": item["title"], "url": item["url"]}
            for item in threads
        ],
    }
    results = api_request("POST", DISCOVER_PATH, payload)
    if not isinstance(results, list) or len(results) != len(threads):
        raise RuntimeError("forum discover response count mismatch")
    for item, result in zip(threads, results):
        if not isinstance(result, dict) or result.get("tid") != item["tid"] or not result.get("id"):
            raise RuntimeError("forum discover response item mismatch")
        if result.get("disposition") not in {"created", "pending", "duplicate"}:
            raise RuntimeError("forum discover returned invalid disposition")
    return results


def submit_forum_inspection(post_id, item):
    status = item.get("inspection_status") or "failed"
    included = should_notify(item)
    reasons = []
    if item.get("attachments"):
        reasons.append("attachment")
    if item.get("ed2k"):
        reasons.append("ed2k")
    if status in {"restricted", "failed"}:
        reasons.append(status)
    if not included and not reasons:
        reasons.append("no_relevant_resources")
    payload = {
        "status": status,
        "filter_decision": "included" if included else "excluded",
        "filter_reasons": reasons,
        "fetch_method": item.get("source", "") if status == "inspected" else "",
        "error_summary": str(item.get("error_summary") or "")[:4096],
        "attachments": list(item.get("attachments") or [])[:100],
        "ed2k_links": list(item.get("ed2k") or [])[:100],
    }
    return api_request(
        "PUT",
        f"/api/v1/integrations/hermes/forum-posts/{post_id}/inspection",
        payload,
    )


def dedupe_threads(threads):
    unique = []
    seen = set()
    for item in threads:
        key = item.get("key")
        if not key or key in seen:
            continue
        seen.add(key)
        unique.append(item)
    return unique


def parse_thread_row(row_tid, row_html, forum_url):
    link_pattern = (
        r'''(?is)<a\b[^>]*\bhref=["']([^"']*(?:thread-\d+-[^"']*|'''
        r'''mod=viewthread[^"']*tid=%s)[^"']*)["'][^>]*\bclass=["'][^"']*\bxst\b[^"']*["'][^>]*>(.*?)</a>'''
        % re.escape(row_tid)
    )
    link_match = re.search(link_pattern, row_html)
    if not link_match:
        link_pattern = (
            r'''(?is)<a\b[^>]*\bclass=["'][^"']*\bxst\b[^"']*["'][^>]*'''
            r'''href=["']([^"']*(?:thread-\d+-[^"']*|mod=viewthread[^"']*tid=%s)[^"']*)["'][^>]*>(.*?)</a>'''
            % re.escape(row_tid)
        )
        link_match = re.search(link_pattern, row_html)

    if link_match:
        href, label = link_match.groups()
    else:
        href_match = re.search(
            r'''(?is)<a\b[^>]*\bhref=["']([^"']*(?:thread-%s-|mod=viewthread[^"']*tid=%s)[^"']*)["']'''
            % (re.escape(row_tid), re.escape(row_tid)),
            row_html,
        )
        href = href_match.group(1) if href_match else f"forum.php?mod=viewthread&tid={row_tid}"
        label = row_html

    url = normalize_url(urljoin(forum_url, unescape(href).replace("&amp;", "&")))
    title = clean_title(html_to_text(label))
    if not title or title.isdigit() or is_excluded(url, title):
        return None

    tid = thread_id(url) or row_tid
    if not tid:
        return None
    return {
        "key": f"tid:{tid}",
        "tid": tid,
        "title": title,
        "url": url,
        "snippet": "",
        "source": "chrome-cdp",
    }


def parse_forum_threads(fetch, forum_url):
    html = fetch.get("html") or ""
    rows = re.findall(
        r'''(?is)<tbody\b[^>]*\bid=["']normalthread_(\d+)["'][^>]*>(.*?)</tbody>''',
        html,
    )
    if not rows:
        rows = [
            (thread_id(href), label)
            for href, label in re.findall(
                r'''(?is)<a\b[^>]*\bhref=["']([^"']*(?:thread-\d+-[^"']*|'''
                r'''mod=viewthread[^"']*tid=\d+)[^"']*)["'][^>]*>(.*?)</a>''',
                html,
            )
        ]

    results = []
    seen_tids = set()
    for row_tid, row_html in rows:
        item = parse_thread_row(row_tid, row_html, forum_url)
        if not item or item["tid"] in seen_tids:
            continue
        seen_tids.add(item["tid"])
        results.append(item)

    return results


def html_to_text(html):
    text = re.sub(r"(?is)<script.*?</script>|<style.*?</style>", " ", html or "")
    text = re.sub(r"(?i)<br\s*/?>|</p>|</div>|</li>|</tr>|</h[1-6]>", "\n", text)
    return clean_snippet(unescape(re.sub(r"<[^>]+>", " ", text)))


def extract_html_links(html, base_url):
    return [
        {"url": urljoin(base_url, unescape(match))}
        for match in re.findall(r'''(?is)<a\b[^>]*\bhref=["']([^"']+)["']''', html or "")
    ]


def is_blocked_or_permission_text(text):
    markers = (
        "正在进行安全验证", "Cloudflare", "请稍候",
        "您需要登录后才可以下载或查看", "本帖隐藏的内容需要", "阅读权限高于", "需要阅读权限",
        "满18岁，请点此进入", "If you are over 18", "警告 / WARNING",
        "本物品內容可能令人反感", "enter-btn", "safeid=", "safeid_",
    )
    return any(marker in text for marker in markers)


def extract_ed2k(text):
    return sorted(set(clean_snippet(match) for match in ED2K_RE.findall(text or "")))


def extract_attachments(text, links, base_url):
    found = set()
    for match in ATTACHMENT_HINT_RE.findall(text or ""):
        found.add(urljoin(base_url, match.replace("&amp;", "&")))
    for link in links or []:
        if isinstance(link, dict):
            href = link.get("url") or link.get("href") or ""
        else:
            href = link if isinstance(link, str) else ""
        if not href or IMAGE_EXT_RE.search(href):
            continue
        if "attachment" in href or "aid=" in href:
            found.add(urljoin(base_url, href.replace("&amp;", "&")))
    return sorted(found)


def save_last_forum_threads(threads):
    payload = {"updated_at": int(time.time()), "threads": threads[:100]}
    atomic_write(LAST_THREADS_PATH, json.dumps(payload, ensure_ascii=False, indent=2))


def should_notify(item):
    if item.get("attachments") or item.get("ed2k"):
        return True
    # 明确受限的帖子仍提醒用户。
    return bool(item.get("permission_note"))


def remove_preview_media(item):
    raw = str(item.get("preview_media") or "")
    if not raw:
        return
    try:
        path = Path(raw).resolve()
        media_root = MEDIA.resolve()
        if path.is_relative_to(media_root) and path.is_file():
            path.unlink()
    except OSError:
        pass


def candidate_from_discovery(item, result):
    return normalize_candidate(
        {
            "id": result.get("id"),
            "tid": item.get("tid"),
            "title": item.get("title"),
            "url": item.get("url"),
        }
    )


def candidate_from_thread(item):
    return normalize_candidate(
        {
            "id": "",
            "tid": item.get("tid"),
            "title": item.get("title"),
            "url": item.get("url"),
        }
    )


def candidate_item(entry):
    return {
        "key": f"tid:{entry['tid']}",
        "tid": entry["tid"],
        "title": entry["title"],
        "url": entry["url"],
        "snippet": "",
        "source": "monitor-queue",
    }


def discover_monitor_candidates(state, browser):
    page_threads_seen = []
    for page in range(1, MAX_FORUM_PAGES + 1):
        page_threads = fetch_page(browser, page)
        page_threads_seen.extend(page_threads)
        state["candidates"] = merge_candidate_queue(
            state["candidates"],
            [candidate_from_thread(item) for item in page_threads],
        )
        save_monitor_state(state)
        save_last_forum_threads(dedupe_threads(page_threads_seen))

        results = discover_forum_threads(page_threads)
        log("新帖查重", total=len(results), created=sum(r["disposition"] == "created" for r in results))
        for item, result in zip(page_threads, results):
            incoming = candidate_from_discovery(item, result)
            index = find_queue_index(state["candidates"], incoming["tid"])
            existing = state["candidates"][index] if index is not None else None
            if result["disposition"] in {"created", "pending"}:
                state["candidates"] = merge_candidate_queue(state["candidates"], [incoming])
            elif existing is not None and (
                existing.get("prepared") is not None
                or existing.get("editing_title_checks", 0) > 0
            ):
                state["candidates"] = merge_candidate_queue(state["candidates"], [incoming])
            else:
                remove_queue_entry(state["candidates"], incoming["tid"])
        save_monitor_state(state)
        if not all(result["disposition"] in {"created", "pending"} for result in results):
            break
    if not page_threads_seen:
        raise RuntimeError("forum discovery returned no pages")


def find_queue_index(queue, tid):
    return next((index for index, entry in enumerate(queue) if entry.get("tid") == tid), None)


def replace_candidate(state, entry, move_to_end=False):
    normalized = normalize_candidate(entry)
    index = find_queue_index(state["candidates"], normalized["tid"])
    if index is None:
        state["candidates"].append(normalized)
        return
    state["candidates"][index] = normalized
    if move_to_end:
        state["candidates"].append(state["candidates"].pop(index))


def remove_queue_entry(queue, tid):
    index = find_queue_index(queue, tid)
    return queue.pop(index) if index is not None else None


def enrich_candidate(entry, browser):
    item = candidate_item(entry)
    try:
        return enrich_thread(item, browser)
    except Exception as exc:
        failed = dict(item)
        failed.update(
            {
                "ed2k": [],
                "attachments": [],
                "permission_note": "",
                "inspection_status": "failed",
                "error_summary": f"{type(exc).__name__}: {exc}",
                "preview_media": "",
            }
        )
        return failed


def select_process_batch(candidates, now=None):
    now = int(time.time() if now is None else now)
    normalized = [normalize_candidate(entry) for entry in candidates]
    ready = [
        entry
        for entry in normalized
        if entry.get("prepared") is not None or entry.get("resource_wait_until", 0) == 0
    ]
    due = [
        entry
        for entry in normalized
        if entry.get("prepared") is None
        and 0 < entry.get("resource_wait_until", 0) <= now
    ]
    return (ready + due)[:MAX_PROCESS_ITEMS]


def should_defer_resource_inspection(item):
    return (
        item.get("inspection_status") == "inspected"
        and title_expects_resources(item.get("title"))
        and not item.get("attachments")
        and not item.get("ed2k")
    )


def defer_candidate_for_resources(entry, now=None):
    now = int(time.time() if now is None else now)
    entry = normalize_candidate(entry)
    entry["resource_wait_started_at"] = entry.get("resource_wait_started_at") or now
    entry["resource_wait_checks"] += 1
    entry["resource_wait_until"] = now + resource_recheck_delay(entry["resource_wait_checks"])
    entry["prepared"] = None
    return entry


def editing_placeholder_inspection(entry):
    item = candidate_item(entry)
    item.update(
        {
            "ed2k": [],
            "attachments": [],
            "permission_note": "",
            "inspection_status": "inspected",
            "error_summary": "帖子标题连续 3 次仍为“修改中请稍等”，未推送并停止重查。",
            "preview_media": "",
        }
    )
    return item


def process_candidate_queue(state, browser):
    batch = select_process_batch(state["candidates"])
    if not batch:
        return []

    items = [candidate_item(entry) for entry in batch]
    results = discover_forum_threads(items)
    errors = []
    for batch_entry, result in zip(batch, results):
        index = find_queue_index(state["candidates"], batch_entry["tid"])
        if index is None:
            continue
        entry = normalize_candidate(state["candidates"][index])
        entry["id"] = result["id"]

        # 服务端已有定稿时，只重放本地已准备的同一检查结果。
        if (
            result["disposition"] == "duplicate"
            and entry.get("prepared") is None
            and entry.get("editing_title_checks", 0) == 0
        ):
            remove_queue_entry(state["candidates"], entry["tid"])
            save_monitor_state(state)
            continue

        if entry.get("prepared") is None:
            if is_editing_placeholder_title(entry["title"]):
                entry["editing_title_checks"] += 1
                if entry["editing_title_checks"] < 3:
                    replace_candidate(state, entry, move_to_end=True)
                    save_monitor_state(state)
                    continue
                try:
                    submit_forum_inspection(entry["id"], editing_placeholder_inspection(entry))
                except Exception as exc:
                    replace_candidate(state, entry, move_to_end=True)
                    save_monitor_state(state)
                    errors.append(f"tid {entry['tid']} placeholder inspection failed: {type(exc).__name__}")
                    continue
                remove_queue_entry(state["candidates"], entry["tid"])
                save_monitor_state(state)
                continue
            if browser.verify:
                break
            enriched = enrich_candidate(entry, browser)
            if enriched.get("inspection_status") == "failed":
                entry["attempts"] += 1
                replace_candidate(state, entry, move_to_end=True)
                save_monitor_state(state)
                reason = clean_snippet(enriched.get("error_summary") or "content fetch failed")
                errors.append(f"tid {entry['tid']} content fetch failed: {reason[:240]}")
                continue
            if "save_cursor" not in state and should_defer_resource_inspection(enriched):
                entry = defer_candidate_for_resources(entry)
                replace_candidate(state, entry, move_to_end=True)
                save_monitor_state(state)
                continue
            entry["resource_wait_started_at"] = 0
            entry["resource_wait_checks"] = 0
            entry["resource_wait_until"] = 0
            entry["prepared"] = normalize_prepared_item(enriched, entry)
            replace_candidate(state, entry)
            save_monitor_state(state)

        try:
            submit_forum_inspection(entry["id"], entry["prepared"])
            log("检查入库", tid=entry["tid"], method=entry["prepared"]["source"])
        except Exception as exc:
            entry["attempts"] += 1
            replace_candidate(state, entry, move_to_end=True)
            save_monitor_state(state)
            errors.append(f"tid {entry['tid']} inspection persistence failed: {type(exc).__name__}")
            continue

        remove_queue_entry(state["candidates"], entry["tid"])
        if should_notify(entry["prepared"]):
            state["notifications"] = merge_notification_queue(
                state["notifications"],
                [entry["prepared"]],
            )
        save_monitor_state(state)
    return errors


def deliver_notification_queue(state):
    errors = []
    batch_tids = [entry["tid"] for entry in state["notifications"][:MAX_PROCESS_ITEMS]]
    for tid in batch_tids:
        index = find_queue_index(state["notifications"], tid)
        if index is None:
            continue
        item = normalize_prepared_item(state["notifications"][index])
        success, error = delivery.deliver(dict(item, history="save_cursor" in state))
        if success:
            remove_queue_entry(state["notifications"], tid)
            save_monitor_state(state)
            remove_preview_media(item)
            continue
        state["notifications"].append(state["notifications"].pop(index))
        save_monitor_state(state)
        errors.append(f"tid {tid} delivery failed: {error[:500]}")
    return errors


def has_access_gate(html):
    # 回帖可能出现“先确认访问范围”。有正文时看确认按钮，不能用全文中的动词判断。
    if 'enter-btn' in html and re.search(r"""<[^>]+\bclass\s*=\s*["'][^"']*\benter-btn\b""", html, re.I):
        return True
    return ("确认访问" in html or "您即将访问" in html) and not POST_MESSAGE_RE.search(html)


def readable_post(html):
    # 错误页、重定向和站点验证可能返回 200 且保留原 URL。只接收真实首帖或论坛明确提示。
    if has_access_gate(html) or re.search(r"Just a moment|Verify you are human|正在进行安全验证", html, re.I):
        return False
    if POST_MESSAGE_RE.search(html):
        return True
    # 审核中与已删除共用提示。仍按原资源等待规则复查，不能触发切换浏览器和验证提醒。
    if re.search(r"""<div\b[^>]*\bid=["']messagetext["'][^>]*>\s*<p>\s*抱歉，指定的主题不存在或已被删除或正在被审核\s*</p>""", html, re.I):
        return True
    return any(note in html for note in ("您需要登录后才可以下载或查看", "本帖隐藏的内容需要",
                                         "阅读权限高于", "需要阅读权限"))


def extract(browser, url):
    """整页不可读时切换独立浏览器，不能把故障写入不可变检查结果。"""
    for _ in range(2):
        try:
            data = browser.command('extract', url)
            html = data.get('html', '')
            if data.get('ok') and html:
                final = data['url']
                if query_value(url, 'mod') == 'forumdisplay':
                    if (query_value(final, 'fid') == '95'
                            and (query_value(final, 'page') or '1') == (query_value(url, 'page') or '1')
                            and parse_forum_threads(data, final)):
                        return data
                elif thread_id(final) == thread_id(url) and readable_post(html):
                    return data
        except Exception as exc:
            log('页面读取异常', error=type(exc).__name__)
        if browser.backend == '115':
            browser.fallback()
        else:
            browser.verify = True
            break
    raise RuntimeError('论坛页面不可用，保留原队列')


def fetch_page(browser, page):
    url = BOARD if page == 1 else f'{BOARD}&page={page}'
    rows = dedupe_threads(parse_forum_threads(extract(browser, url), url))
    if not rows:
        raise RuntimeError('版块页未读到主题')
    log('版块读取', browser=browser.backend, page=page, rows=len(rows))
    return rows


def resources(data, url):
    html = data['html']
    text = html_to_text(html)
    return extract_attachments(text, data.get('links') or extract_html_links(html, url), url), extract_ed2k(text)


def quick_read(browser, url):
    try:
        data = browser.command('light-thread', url, timeout=15)
        if not data or data.get('url') != url or not data.get('html'):
            return None
        html = data['html']
        if is_blocked_or_permission_text(html) or has_access_gate(html) or re.search(
                r'Just a moment|Verify you are human|challenge-platform', html, re.I):
            return None
        attachments, ed2k = resources(data, url)
        if not (attachments or ed2k) or ('ed2k://' in html.lower() and not ed2k):
            return None
        if re.search(r'attachment\.php|mod=attachment', html, re.I) and not attachments:
            return None
        return data
    except Exception:
        return None


def preview(browser, item, images):
    for image in list(dict.fromkeys(images or []))[:3] + [None]:
        cmd = 'light-image' if image else 'download-image'
        try:
            data = browser.command(cmd, item['url'], str(MEDIA), 'forum_' + item['tid'],
                                   data=image, timeout=25 if image else 55)
            path = Path(data.get('path', '')).resolve()
            if data.get('ok') and path.is_relative_to(MEDIA.resolve()) and path.is_file() and path.stat().st_size:
                return str(path)
        except Exception as exc:
            log('预览图读取失败', error=type(exc).__name__)
    log('预览不可用，保留文字推送', tid=item['tid'])
    return ''


def enrich_thread(item, browser):
    url = item['url']
    data = quick_read(browser, url)
    fast = bool(data)
    if not fast:
        data = extract(browser, url)
    item['attachments'], item['ed2k'] = resources(data, url)
    blocked = not fast and is_blocked_or_permission_text(data['html'])
    item.update(source=browser.backend + ('-cdp-fetch' if fast else '-cdp'),
                inspection_status='restricted' if blocked else 'inspected',
                permission_note='帖子需要权限。' if blocked else '', error_summary='', preview_media='')
    # 单帖权限提示没有首帖，重开同一页只会再次加载登录表单。部分可读时保留原有预览。
    if should_notify(item) and (not blocked or POST_MESSAGE_RE.search(data['html'])):
        item['preview_media'] = preview(browser, item, data.get('previews'))
    return item
