def cdp_fetch(url):
    if not CDP_HELPER.exists():
        return {"ok": False, "reason": "cdp helper missing"}
    try:
        proc = subprocess.run(
            ["node", str(CDP_HELPER), "extract", url],
            text=True,
            capture_output=True,
            timeout=30,
            check=False,
            cwd=str(CDP_HELPER.parent),
        )
    except subprocess.TimeoutExpired:
        return {"ok": False, "reason": "cdp fetch timed out"}
    if proc.returncode != 0:
        return {"ok": False, "reason": "cdp fetch failed"}
    try:
        data = extract_json(proc.stdout)
    except Exception:
        return {"ok": False, "reason": "cdp returned no JSON"}
    if not data.get("ok"):
        return {"ok": False, "reason": data.get("reason") or "cdp unavailable"}

    text = data.get("text") or ""
    html = data.get("html") or ""
    title = data.get("title") or ""
    if not html and not text:
        return {"ok": False, "reason": "empty cdp content"}
    resolved_url = data.get("url") or url
    # Listing pages can contain permission-related labels in ordinary rows or
    # navigation. Complete thread rows are stronger evidence for this context;
    # thread pages still preserve the stricter gate detection below.
    if is_blocked_or_permission_text(f"{title}\n{text}\n{html}") and not is_readable_forum_listing(
        resolved_url, html
    ):
        return {"ok": False, "reason": "permission or verification required"}
    return {
        "ok": True,
        "markdown": clean_snippet(text) or html_to_text(html),
        "html": html,
        "links": data.get("links") or [],
        "title": title,
        "url": resolved_url,
        "method": "chrome-cdp",
    }

