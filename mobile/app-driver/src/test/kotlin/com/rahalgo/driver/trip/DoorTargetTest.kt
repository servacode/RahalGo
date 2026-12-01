package com.rahalgo.driver.trip

import com.rahalgo.shared.model.CustomerLive
import com.rahalgo.shared.model.DriverOrder
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * **إلى أين يُقاد بعد الاستلام — الدبّوسُ أم الزبونُ الآن** (قرارُ المالك ٢٠٢٦-١٠-١٦).
 *
 * **بعيدٌ عن الدبّوس وحديثٌ ⇒ إليه** · **قريبٌ ⇒ الدبّوس** · **شائخٌ ⇒ الدبّوس بكلمة**
 * · **ولا وقتَ له ⇒ لا يُصدَّق.**
 */
class DoorTargetTest {

    private val now = java.time.OffsetDateTime.parse("2026-10-16T12:00:00+03:00").toInstant().toEpochMilli()

    private fun live(ageSec: Long, gapM: Double, switchM: Long = 150, precise: Boolean = true) = CustomerLive(
        lat = 35.956, lng = 39.008, accuracyM = if (precise) 10.0 else 45.0,
        at = java.time.Instant.ofEpochMilli(now - ageSec * 1000).atOffset(java.time.ZoneOffset.ofHours(3)).toString(),
        pinGapM = gapM, switchM = switchM, precise = precise,
    )

    /**
     * **التقريبيُّ لا يحوّل الطريقَ ولو بعُد** (قرارُ المالك ٢٠٢٦-١٠-١٦) — والدقيقُ فوق الخمسين يحوّل.
     */
    @Test
    fun `an imprecise point never switches even far from the pin`() {
        assertEquals(DoorTarget.Pin(staleLive = false), doorTarget(live(10, gapM = 900.0, switchM = 50, precise = false), false, now))
        // **وكان يُقاد إليه فصار تقريبيّاً** — يعود إلى الدبّوس، **ولا «شاخ»**: الموقعُ حديث.
        assertEquals(DoorTarget.Pin(staleLive = false), doorTarget(live(10, gapM = 900.0, switchM = 50, precise = false), true, now))
        assertTrue(doorTarget(live(10, gapM = 60.0, switchM = 50, precise = true), false, now) is DoorTarget.Live)
        assertTrue(doorTarget(live(10, gapM = 40.0, switchM = 50, precise = true), false, now) is DoorTarget.Pin)
    }

    @Test
    fun `a payload without the precise flag is not trusted`() {
        val old = kotlinx.serialization.json.Json { ignoreUnknownKeys = true }
            .decodeFromString(CustomerLive.serializer(), """{"lat":35.9,"lng":39.0,"pin_gap_m":900,"switch_m":50}""")
        assertEquals(false, old.precise)
    }

    @Test
    fun `far from the pin and fresh switches the route to the customer`() {
        val t = doorTarget(live(ageSec = 20, gapM = 320.0), hadLive = false, nowMs = now)
        assertTrue(t is DoorTarget.Live)
        t as DoorTarget.Live
        assertEquals(35.956, t.lat, 1e-9)
        assertEquals(20L, t.ageSec)
    }

    @Test
    fun `the threshold comes from the dashboard setting`() {
        assertTrue(doorTarget(live(10, gapM = 320.0, switchM = 500), false, now) is DoorTarget.Pin)
        assertTrue(doorTarget(live(10, gapM = 320.0, switchM = 300), false, now) is DoorTarget.Live)
    }

    @Test
    fun `near the pin keeps the pin without a note`() {
        assertEquals(DoorTarget.Pin(staleLive = false), doorTarget(live(5, gapM = 60.0), hadLive = false, nowMs = now))
        // **ولو كان يُقاد إليه فعاد قريباً من دبّوسه** — لا «شاخ»: الموقعُ حديث.
        assertEquals(DoorTarget.Pin(staleLive = false), doorTarget(live(5, gapM = 60.0), hadLive = true, nowMs = now))
    }

    @Test
    fun `last known point keeps guiding after two minutes`() {
        // **قرارُ المالك ٢٠٢٦-١٢-٠١**: نتُّه انقطع أو سكّر التطبيق ⇒ آخرُ موقعٍ معروفٍ يبقى الوجهة.
        assertTrue(doorTarget(live(121, gapM = 900.0), hadLive = true, nowMs = now) is DoorTarget.Live)
        assertTrue(doorTarget(live(1800, gapM = 900.0), hadLive = false, nowMs = now) is DoorTarget.Live)
        // **والقريبُ من الدبّوس أو التقريبيُّ لا يسحب الطريقَ كما كان.**
        assertEquals(DoorTarget.Pin(staleLive = false), doorTarget(live(300, gapM = 40.0), hadLive = false, nowMs = now))
    }

    @Test
    fun `a vanished point after switching returns to the pin with a note`() {
        assertEquals(DoorTarget.Pin(staleLive = true), doorTarget(null, hadLive = true, nowMs = now))
        assertEquals(DoorTarget.Pin(staleLive = false), doorTarget(null, hadLive = false, nowMs = now))
    }

    @Test
    fun `a point without a readable time is never trusted`() {
        val bad = live(0, gapM = 900.0).copy(at = "")
        assertEquals(DoorTarget.Pin(staleLive = true), doorTarget(bad, hadLive = true, nowMs = now))
        assertEquals(null, liveAgeSec(bad, now))
    }

    @Test
    fun `arrival is measured at the customer when the route switched`() {
        val o = DriverOrder(status = "on_the_way", lat = 35.9528, lng = 39.0079, dropoffKnown = true)
        assertEquals(ArrivalPoint.At(35.9528, 39.0079), arrivalPoint(o))
        assertEquals(ArrivalPoint.At(35.956, 39.008), arrivalPoint(o, 35.956 to 39.008))
        // **وبابٌ لا يُعرف يبقى «لا يُعرف»** — ولو وصل موقعٌ مباشر.
        assertEquals(ArrivalPoint.Unknown, arrivalPoint(o.copy(dropoffKnown = false), 35.956 to 39.008))
    }
}
