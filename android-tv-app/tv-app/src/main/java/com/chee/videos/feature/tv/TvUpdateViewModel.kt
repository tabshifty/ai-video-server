package com.chee.videos.feature.tv

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import dagger.hilt.android.lifecycle.HiltViewModel
import java.io.File
import javax.inject.Inject
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

internal sealed interface TvUpdateUi {
    data object Checking : TvUpdateUi
    data class Message(val text: String, val retry: Boolean = false) : TvUpdateUi
    data class Offer(val update: TvUpdateResult.Available) : TvUpdateUi
    data class Downloading(val percent: Int) : TvUpdateUi
    data class Ready(val update: TvUpdateResult.Available, val file: File) : TvUpdateUi
}

@HiltViewModel
internal class TvUpdateViewModel @Inject constructor(private val source: TvUpdateSource) : ViewModel() {
    private val _state = MutableStateFlow<TvUpdateUi?>(null)
    val state = _state.asStateFlow()
    private var job: Job? = null
    private var checkedThisVisit = false

    fun foreground(baseUrl: String, token: String) {
        // 从授权页或系统安装器返回时延续当前操作，本轮不再触发自动提示。
        if (_state.value != null) checkedThisVisit = true
        if (checkedThisVisit) return
        // 登录态刷新时，尚未完成或因旧令牌失败的静默检查可以用新令牌重试。
        job?.cancel()
        check(baseUrl, token)
    }

    fun background() {
        checkedThisVisit = false
        if (_state.value == null) job?.cancel()
    }

    fun manualCheck(baseUrl: String, token: String) {
        if (_state.value != null && _state.value !is TvUpdateUi.Message) return
        checkedThisVisit = true
        _state.value = TvUpdateUi.Checking
        if (job?.isActive != true) check(baseUrl, token)
    }

    private fun check(baseUrl: String, token: String) {
        job = viewModelScope.launch {
            try {
                val result = source.check(baseUrl, token)
                ensureActive()
                checkedThisVisit = true
                if (result is TvUpdateResult.Available) {
                    _state.value = TvUpdateUi.Offer(result)
                } else if (_state.value == TvUpdateUi.Checking) {
                    val message = when (result) {
                        TvUpdateResult.Empty -> "服务器还没有发布 TV 安装包"
                        TvUpdateResult.Incompatible -> "已发布新版，但暂时没有适合这台设备的安装包"
                        else -> "当前已是最新版本"
                    }
                    _state.value = TvUpdateUi.Message(message)
                }
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                ensureActive()
                if (_state.value == TvUpdateUi.Checking) {
                    _state.value = TvUpdateUi.Message("检查更新失败，请检查网络和服务器后重试", retry = true)
                }
            }
        }
    }

    fun download(baseUrl: String, token: String) {
        val update = (_state.value as? TvUpdateUi.Offer)?.update ?: return
        _state.value = TvUpdateUi.Downloading(0)
        job = viewModelScope.launch {
            try {
                val file = source.download(baseUrl, token, update) {
                    ensureActive()
                    _state.value = TvUpdateUi.Downloading(it)
                }
                ensureActive()
                _state.value = TvUpdateUi.Ready(update, file)
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                ensureActive()
                _state.value = TvUpdateUi.Message("下载或校验失败，请检查网络、存储空间和安装包后重试", retry = true)
            }
        }
    }

    fun dismiss() {
        job?.cancel()
        _state.value = null
    }
}
