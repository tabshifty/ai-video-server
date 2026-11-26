package com.chee.videos.feature.tv

import com.chee.videos.core.model.tvDramaAccountKey
import java.util.Base64
import org.junit.Assert.*
import org.junit.Test

class TvDramaPolicyTest {
    @Test fun seekUsesFiveSecondsAndClampsAtBothEdges() {
        assertEquals(17_000L, dramaSeekTarget(12_000, 30_000, true))
        assertEquals(7_000L, dramaSeekTarget(12_000, 30_000, false))
        assertEquals(0L, dramaSeekTarget(2_000, 30_000, false))
        assertEquals(30_000L, dramaSeekTarget(28_000, 30_000, true))
        assertEquals(0L, dramaSeekTarget(0, -1, true))
    }
    @Test fun progressScopeSurvivesTokenRefreshButSeparatesAccountsAndServers() {
        fun token(subject: String, expiry: Int) = "header." + Base64.getUrlEncoder().withoutPadding()
            .encodeToString("{\"sub\":\"$subject\",\"exp\":$expiry}".toByteArray()) + ".signature"
        val first = tvDramaAccountKey("http://server/", token("user-a", 1))
        assertEquals(first, tvDramaAccountKey("http://server", "Bearer " + token("user-a", 2)))
        assertNotEquals(first, tvDramaAccountKey("http://server", token("user-b", 1)))
        assertNotEquals(first, tvDramaAccountKey("http://other", token("user-a", 1)))
        assertNull(tvDramaAccountKey("http://server", "invalid"))
    }
    @Test fun routesKeepDramaSeparateFromLongFormAndEncodeIdentifiers() {
        assertEquals("tv/drama/a%2Fb", buildTvDramaPlayerRoute("a/b"))
        assertEquals(TvHomeMenuItem.Movie, TvHomeMenuItem.defaultSelected())
        assertFalse(TvHomeMenuItem.Drama.isContentKind)
    }
}
