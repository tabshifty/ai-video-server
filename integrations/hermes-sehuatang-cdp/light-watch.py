# 仅对确认完整且能提取到资源的正文省略页面导航。其余交给原有 CDP 和备用路径。
def light_thread(url):
    try:
        result = subprocess.run(
            ["node", str(CDP_HELPER), "light-thread", url], text=True,
            capture_output=True, timeout=14, check=True, cwd=str(CDP_HELPER.parent),
        )
        data = json.loads(result.stdout)
        if not data or data.get("url") != url or not is_thread_url(url):
            return None
        html = data["html"]
        if is_blocked_or_permission_text(html) or re.search(
            r"Just a moment|Verify you are human|challenge-platform|确认访问|您即将访问", html, re.I
        ):
            return None
        text = html_to_text(html)
        links = extract_html_links(html, url)
        ed2k = extract_ed2k(text)
        attachments = extract_attachments(text, links, url)
        if not ed2k and not attachments:
            return None
        if "ed2k://" in html.lower() and not ed2k:
            return None
        if re.search(r"attachment\.php|mod=attachment", html, re.I) and not attachments:
            return None
        return {"ok": True, "markdown": text, "html": html, "links": links,
                "url": url, "method": "chrome-cdp-fetch", "preview": data.get("preview")}
    except (OSError, subprocess.SubprocessError, ValueError, KeyError, TypeError, AttributeError):
        return None
