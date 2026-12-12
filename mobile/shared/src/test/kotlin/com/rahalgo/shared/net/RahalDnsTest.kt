package com.rahalgo.shared.net

import java.net.InetAddress
import java.net.UnknownHostException
import okhttp3.Dns
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

/** **خدمةُ الأسماء صامتةٌ والخادمُ يردّ** — ما قِيس على سيريتل ٢٠٢٦-١٢-١٢. */
class RahalDnsTest {
    private val host = "api.rahalgo.com"
    private fun ip(s: String) = InetAddress.getByName(s)

    private class Fake(var answer: () -> List<InetAddress>) : Dns {
        @Volatile var asked = 0
        override fun lookup(hostname: String): List<InetAddress> { asked++; return answer() }
    }

    private class Mem(val m: MutableMap<String, List<String>> = mutableMapOf()) : RahalDns.Store {
        override fun load(host: String) = m[host].orEmpty()
        override fun save(host: String, ips: List<String>) { m[host] = ips }
    }

    private val dead = { throw UnknownHostException("dead") }

    @Test fun systemAnswerWinsAndIsSaved() {
        val mem = Mem()
        val d = RahalDns(Fake { listOf(ip("203.0.113.7")) }).apply { store = mem }
        assertEquals(listOf(ip("203.0.113.7")), d.lookup(host))
        assertEquals(listOf("203.0.113.7"), mem.m[host])
    }

    @Test fun deadDnsUsesLastKnownThenBuiltIn() {
        val d = RahalDns(Fake(dead)).apply { store = Mem(mutableMapOf(host to listOf("203.0.113.7"))) }
        assertEquals(listOf(ip("203.0.113.7"), ip(RahalDns.SERVER_IP)), d.lookup(host))
    }

    @Test fun deadDnsOnFirstOpenUsesBuiltIn() {
        assertEquals(listOf(ip(RahalDns.SERVER_IP)), RahalDns(Fake(dead)).lookup(host))
    }

    @Test fun slowDnsDoesNotHoldTheCall() {
        val slow = Fake { Thread.sleep(5_000); throw UnknownHostException("slow") }
        val t0 = System.nanoTime()
        assertEquals(listOf(ip(RahalDns.SERVER_IP)), RahalDns(slow, waitMs = 100).lookup(host))
        assertTrue((System.nanoTime() - t0) / 1_000_000 < 2_000)
    }

    @Test fun recentFailureIsNotWaitedAgainThenSystemIsRetried() {
        var clock = 0L
        val f = Fake(dead)
        val d = RahalDns(f, retrySystemMs = 1_000, now = { clock })
        d.lookup(host); d.lookup(host)
        assertEquals(1, f.asked)
        clock = 1_001
        f.answer = { listOf(ip("203.0.113.9")) }
        assertEquals(listOf(ip("203.0.113.9")), d.lookup(host))
    }

    @Test fun otherHostsStayOnTheSystem() {
        for (h in listOf("google.com", "evilrahalgo.com", "rahalgo.com.evil.net")) {
            assertThrows(UnknownHostException::class.java) { RahalDns(Fake(dead)).lookup(h) }
        }
    }

    @Test fun portalAddressAndCorruptStoreAreNotKept() {
        val mem = Mem()
        RahalDns(Fake { listOf(ip("192.168.1.1")) }).apply { store = mem }.lookup(host)
        assertTrue(mem.m.isEmpty())
        mem.m[host] = listOf("not-an-ip", "")
        assertEquals(listOf(ip(RahalDns.SERVER_IP)), RahalDns(Fake(dead)).apply { store = mem }.lookup(host))
    }
}
