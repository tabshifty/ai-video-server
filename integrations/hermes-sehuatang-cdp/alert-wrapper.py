def cdp_fetch(url):
    result = _cdp_fetch_without_verification_alert(url)
    from sehuatang_verification_alert import needs_alert, notify
    if needs_alert(url, result):
        try:
            notify(STATE_DIR, hermes_send_binary(), HERMES_DELIVERY_TARGET)
        except Exception as exc:
            print(f"Hermes verification alert failed: {type(exc).__name__}", file=sys.stderr)
    return result
