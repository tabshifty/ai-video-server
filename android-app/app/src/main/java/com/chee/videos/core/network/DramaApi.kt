package com.chee.videos.core.network

import com.chee.videos.core.model.*
import retrofit2.http.*

/** 短剧专用接口，避免进入通用视频白名单。 */
interface DramaApi {
    @GET
    suspend fun catalog(@Url url: String, @Header("Authorization") bearer: String,
        @Query("page") page: Int, @Query("page_size") pageSize: Int): ApiEnvelope<DramaCatalog>
    @GET
    suspend fun detail(@Url url: String, @Header("Authorization") bearer: String): ApiEnvelope<DramaDetail>
    @POST
    suspend fun progress(@Url url: String, @Header("Authorization") bearer: String,
        @Body progress: DramaProgress): ApiEnvelope<Map<String, Boolean>>
}
