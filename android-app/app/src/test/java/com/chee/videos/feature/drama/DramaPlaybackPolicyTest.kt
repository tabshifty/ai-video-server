package com.chee.videos.feature.drama

import com.chee.videos.core.model.dramaAccountKey
import java.util.Base64
import org.junit.Assert.*
import org.junit.Test

class DramaPlaybackPolicyTest {
    @Test fun seeksFiveSecondsAndClampsToDuration() {
        assertEquals(17_000L, dramaSeekTarget(12_000, 30_000, true))
        assertEquals(7_000L, dramaSeekTarget(12_000, 30_000, false))
        assertEquals(0L, dramaSeekTarget(2_000, 30_000, false))
        assertEquals(30_000L, dramaSeekTarget(28_000, 30_000, true))
        assertEquals(0L, dramaSeekTarget(10_000, -1, true))
    }
    @Test fun resumePermissionRespectsBackgroundAndUserPause() {
        assertTrue(dramaMayPlay(resumed = true, pausedByUser = false, ended = false, failed = false))
        assertFalse(dramaMayPlay(false, false, false, false))
        assertFalse(dramaMayPlay(true, true, false, false))
        assertFalse(dramaMayPlay(true, false, true, false))
        assertFalse(dramaMayPlay(true, false, false, true))
    }
    @Test fun accountScopeSurvivesRefreshButSeparatesUsersAndServers() {
        fun token(user: String, expiry: Int) = "header." + Base64.getUrlEncoder().withoutPadding()
            .encodeToString("{\"sub\":\"$user\",\"exp\":$expiry}".toByteArray()) + ".signature"
        val first = dramaAccountKey("http://server/", token("a", 1))
        assertNotNull(first)
        assertEquals(first, dramaAccountKey("http://server", "Bearer " + token("a", 2)))
        assertNotEquals(first, dramaAccountKey("http://server", token("b", 1)))
        assertNotEquals(first, dramaAccountKey("http://other", token("a", 1)))
        assertNull(dramaAccountKey("http://server", "invalid"))
    }
}
