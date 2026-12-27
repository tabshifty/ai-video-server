package com.chee.videos.feature.tv

import android.content.Context
import android.content.Intent
import android.content.pm.PackageInfo
import android.content.pm.PackageManager
import android.content.pm.Signature
import android.net.Uri
import android.os.Build
import android.provider.Settings
import androidx.core.content.FileProvider
import androidx.core.content.pm.PackageInfoCompat
import com.chee.videos.tv.BuildConfig
import java.io.File
import java.util.zip.ZipFile

class TvUpdateFileProvider : FileProvider()

@Suppress("DEPRECATION")
private fun PackageInfo.currentSigners(): Set<Signature> =
    if (Build.VERSION.SDK_INT >= 28) signingInfo?.apkContentsSigners.orEmpty().toSet()
    else signatures.orEmpty().toSet()

@Suppress("DEPRECATION")
internal fun verifyTvUpdate(manager: PackageManager, file: File, update: TvUpdateResult.Available) {
    val flags = if (Build.VERSION.SDK_INT >= 28) PackageManager.GET_SIGNING_CERTIFICATES else PackageManager.GET_SIGNATURES
    val installed = manager.getPackageInfo(BuildConfig.APPLICATION_ID, flags)
    val archive = requireNotNull(manager.getPackageArchiveInfo(file.absolutePath, flags))
    val signers = installed.currentSigners()
    require(archive.packageName == installed.packageName)
    require(PackageInfoCompat.getLongVersionCode(archive) == update.release.versionCode)
    require(update.release.versionCode > PackageInfoCompat.getLongVersionCode(installed))
    require(requireNotNull(archive.applicationInfo).minSdkVersion <= Build.VERSION.SDK_INT)
    require(signers.isNotEmpty() && archive.currentSigners() == signers)
    ZipFile(file).use { apk ->
        require(apk.entries().asSequence().any { it.name.startsWith("lib/${update.apk.abi}/") && it.name.endsWith(".so") })
    }
}

internal fun Context.canInstallTvUpdate(): Boolean =
    runCatching { packageManager.canRequestPackageInstalls() }.getOrDefault(false)

internal fun Context.openTvInstallSettings() {
    val intent = Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, Uri.parse("package:$packageName"))
    if (runCatching { startActivity(intent) }.isFailure) {
        startActivity(Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES))
    }
}

internal fun Context.openTvInstaller(file: File) {
    require(file.isFile)
    val uri = FileProvider.getUriForFile(this, "$packageName.updates", file)
    startActivity(Intent(Intent.ACTION_VIEW).apply {
        setDataAndType(uri, TvApkMimeType)
        addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
    })
}
