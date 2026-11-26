package com.chee.videos.core.model

import com.chee.videos.core.util.UrlBuilder
import com.google.gson.JsonParser
import java.util.Base64

/** 仅用于本地队列分区；服务端仍验证 JWT，客户端解码不承担鉴权。 */
fun tvDramaAccountKey(baseUrl: String, token: String): String? = runCatching {
    val payload = String(Base64.getUrlDecoder().decode(token.removePrefix("Bearer ").split('.')[1]), Charsets.UTF_8)
    val subject = JsonParser.parseString(payload).asJsonObject.get("sub").asString
    require(subject.isNotBlank())
    "${UrlBuilder.normalizeBaseUrl(baseUrl)}|$subject|"
}.getOrNull()
