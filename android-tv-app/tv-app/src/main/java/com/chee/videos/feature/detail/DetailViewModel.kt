package com.chee.videos.feature.detail

import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.chee.videos.core.model.ActionTogglePayload
import com.chee.videos.core.model.AuthExpiredException
import com.chee.videos.core.model.VideoDetailDto
import com.chee.videos.core.model.TvTrackPreference
import com.chee.videos.core.repository.AuthRepository
import com.chee.videos.core.repository.VideoRepository
import com.chee.videos.feature.tv.TvSeriesIdArg
import com.chee.videos.feature.tv.decodeTvRouteArg
import dagger.hilt.android.lifecycle.HiltViewModel
import javax.inject.Inject
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class DetailUiState(
    val loading: Boolean = true,
    val refreshing: Boolean = false,
    val detail: VideoDetailDto? = null,
    val videoType: String = "",
    val baseUrl: String = "",
    val accessToken: String = "",
    val preferredPlaybackProfile: String = "",
    val tvSeekStepSeconds: Int = 10,
    val startFromBeginning: Boolean = false,
    val errorMessage: String? = null,
)

@HiltViewModel
class DetailViewModel @Inject constructor(
    private val savedStateHandle: SavedStateHandle,
    private val videoRepository: VideoRepository,
    private val authRepository: AuthRepository,
) : ViewModel() {

    internal val videoId: String get() = savedStateHandle.get<String>("collectionVideoId") ?: decodeTvRouteArg(savedStateHandle["videoId"])
    private val videoType: String = savedStateHandle.get<String>("videoType").orEmpty()
    internal val startFromBeginning: Boolean = savedStateHandle.get<Boolean>("startFromBeginning") ?: false
    private var requestVersion = 0

    private val _uiState = MutableStateFlow(DetailUiState())
    val uiState: StateFlow<DetailUiState> = _uiState.asStateFlow()

    init {
        // 剧集可复用视频 ID 换源，先由剧集页刷新分集信息，再请求对应视频详情。
        if (savedStateHandle.get<String>(TvSeriesIdArg).isNullOrBlank()) load()
    }

    fun playCollectionVideo(id: String) {
        savedStateHandle["collectionVideoId"] = id
        _uiState.value = DetailUiState()
        load()
    }

    fun load() {
        val videoId = this.videoId
        val versionAtRequest = nextRequestVersion()
        viewModelScope.launch {
            val baseUrl = videoRepository.readActiveBaseUrl().orEmpty()
            val accessToken = videoRepository.readAccessToken().orEmpty()

            val profile = videoRepository.preferredLongFormPlaybackProfile().wireValue
            val seekStep = videoRepository.readTvSeekStepSeconds()
            if (versionAtRequest != requestVersion) return@launch
            _uiState.update {
                val hasExistingDetail = it.detail != null
                it.copy(
                    loading = !hasExistingDetail,
                    refreshing = hasExistingDetail,
                    videoType = videoType,
                    baseUrl = baseUrl,
                    accessToken = accessToken,
                    preferredPlaybackProfile = profile,
                    tvSeekStepSeconds = seekStep,
                    startFromBeginning = startFromBeginning,
                    errorMessage = null,
                )
            }
            if (videoId.isBlank()) {
                _uiState.update {
                    it.copy(
                        loading = false,
                        errorMessage = "视频不存在或播放目标无效",
                    )
                }
                return@launch
            }
            videoRepository.fetchDetail(videoId)
                .onSuccess { detail ->
                    if (versionAtRequest != requestVersion) {
                        return@onSuccess
                    }
                    _uiState.update {
                        it.copy(
                            loading = false,
                            refreshing = false,
                            detail = detail,
                            errorMessage = null,
                        )
                    }
                }
                .onFailure { err ->
                    if (versionAtRequest != requestVersion) {
                        return@onFailure
                    }
                    if (err is AuthExpiredException) {
                        authRepository.logoutLocal()
                    }
                    _uiState.update {
                        it.copy(
                            loading = false,
                            refreshing = false,
                            errorMessage = err.message ?: "详情加载失败",
                        )
                    }
                }
        }
    }

    suspend fun cloudQualities() = videoRepository.fetchCloudQualities(videoId)

    fun toggleLike() = toggleAction { videoRepository.toggleLike(videoId) }

    fun toggleFavorite() = toggleAction { videoRepository.toggleFavorite(videoId) }

    fun toggleDislike() = toggleAction { videoRepository.toggleDislike(videoId) }

    fun reportHistory(videoId: String, watchSeconds: Int, completed: Boolean) {
        if (videoId.isBlank() || watchSeconds <= 0) {
            return
        }
        viewModelScope.launch {
            videoRepository.reportHistory(videoId, watchSeconds, completed)
        }
    }

    suspend fun readTvSubtitlePreference(): TvTrackPreference? =
        videoRepository.readTvSubtitlePreference()

    fun saveTvSubtitlePreference(preference: TvTrackPreference?) {
        viewModelScope.launch {
            videoRepository.saveTvSubtitlePreference(preference)
        }
    }

    suspend fun readTvAudioPreference(): TvTrackPreference? =
        videoRepository.readTvAudioPreference()

    fun saveTvAudioPreference(preference: TvTrackPreference?) {
        viewModelScope.launch {
            videoRepository.saveTvAudioPreference(preference)
        }
    }

    private fun toggleAction(call: suspend () -> Result<ActionTogglePayload>) {
        viewModelScope.launch {
            call().onSuccess { result ->
                _uiState.update { state ->
                    val detail = state.detail ?: return@update state
                    val nextUserState = when (result.action) {
                        "like" -> detail.userState.copy(isLiked = result.enabled, isDisliked = false)
                        "favorite" -> detail.userState.copy(isFavorited = result.enabled)
                        "dislike" -> detail.userState.copy(isDisliked = result.enabled, isLiked = false, isFavorited = false)
                        else -> detail.userState
                    }
                    state.copy(detail = detail.copy(userState = nextUserState))
                }
            }.onFailure { err ->
                if (err is AuthExpiredException) {
                    authRepository.logoutLocal()
                }
                _uiState.update { it.copy(errorMessage = err.message ?: "操作失败") }
            }
        }
    }

    private fun nextRequestVersion(): Int {
        requestVersion += 1
        return requestVersion
    }

}
