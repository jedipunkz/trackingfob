package com.trackingfob.core.network

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class ServerUrlsTest {
    @Test
    fun host_only_becomes_https_root() {
        assertEquals("https://rss.example.com/", ServerUrls.normalize(" rss.example.com ").toString())
    }

    @Test
    fun api_suffix_and_query_are_removed() {
        assertEquals("https://example.com/", ServerUrls.normalize("https://example.com/api/v1/?x=1").toString())
        assertEquals("https://example.com/rss/", ServerUrls.normalize("https://example.com/rss").toString())
    }

    @Test
    fun cleartext_and_garbage_are_rejected() {
        assertNull(ServerUrls.normalize("http://example.com"))
        assertNull(ServerUrls.normalize(""))
        assertNull(ServerUrls.normalize("https://user:pw@example.com"))
    }
}
