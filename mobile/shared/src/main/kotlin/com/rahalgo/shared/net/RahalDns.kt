package com.rahalgo.shared.net

import java.net.InetAddress
import java.net.UnknownHostException
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.ExecutionException
import java.util.concurrent.ExecutorService
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.TimeoutException
import okhttp3.Dns
import okhttp3.OkHttpClient

/**
 * **عنوانُ خادمنا حين تصمت خدمةُ الأسماء** (قرارُ المالك ٢٠٢٦-١٢-١٢).
 *
 * قِيس على جهاز المالك على شبكة سيريتل: الاتّصالُ برقم الخادم ١٠ من ١٠، وتحويلُ
 * الاسم إلى رقمٍ ٠ من ٥ — فالتطبيقُ يقول «لا إنترنت» والخادمُ يردّ.
 *
 * - **النظامُ يُسأل أوّلاً دائماً**، وجوابُه يُحفظ.
 * - إن فشل أو تأخّر عن [waitMs] أُعطي **آخرُ رقمٍ معروف**، ثمّ الرقمُ المكتوبُ هنا.
 * - **لنطاقنا وحدَه** — وما سواه يبقى على النظام.
 *
 * **ولا يُضعف الأمان**: الشهادةُ تُفحص على الاسم لا على الرقم، فرقمٌ خاطئٌ يُرفض.
 */
class RahalDns(
    private val system: Dns = Dns.SYSTEM,
    private val waitMs: Long = 2_500,
    private val retrySystemMs: Long = 30_000,
    private val now: () -> Long = { System.nanoTime() / 1_000_000 },
) : Dns {

    /** **ما يبقى بعد إغلاق التطبيق** — يُركّبه `Core`. */
    interface Store {
        fun load(host: String): List<String>
        fun save(host: String, ips: List<String>)
    }

    @Volatile var store: Store? = null

    private val known = ConcurrentHashMap<String, List<InetAddress>>()
    private val failedAt = ConcurrentHashMap<String, Long>()
    private val pool: ExecutorService = Executors.newCachedThreadPool { r ->
        Thread(r, "rahal-dns").apply { isDaemon = true }
    }

    override fun lookup(hostname: String): List<InetAddress> {
        if (!ours(hostname)) return system.lookup(hostname)
        // **وفشلٌ قريبٌ لا يُنتظر ثانيةً** — يُعطى المعروفُ فوراً، والنظامُ يُعاد سؤالُه بعد [retrySystemMs].
        val last = failedAt[hostname]
        val recentlyFailed = last != null && now() - last < retrySystemMs
        if (recentlyFailed) return fallback(hostname)
        val asked = pool.submit<List<InetAddress>> { askSystem(hostname) }
        return try {
            asked.get(waitMs, TimeUnit.MILLISECONDS)
        } catch (_: TimeoutException) {
            failedAt[hostname] = now()
            fallback(hostname)
        } catch (_: ExecutionException) {
            fallback(hostname)
        } catch (e: InterruptedException) {
            Thread.currentThread().interrupt()
            throw java.io.InterruptedIOException("dns interrupted").apply { initCause(e) }
        }
    }

    private fun askSystem(host: String): List<InetAddress> {
        try {
            val got = system.lookup(host)
            if (got.isEmpty()) throw UnknownHostException(host)
            failedAt.remove(host)
            remember(host, got)
            return got
        } catch (e: Exception) {
            failedAt[host] = now()
            throw e
        }
    }

    private fun remember(host: String, got: List<InetAddress>) {
        // **وعنوانٌ داخليٌّ لا يُحفظ** — صفحةُ دخولِ واي فاي لا خادمُنا.
        val good = got.filterNot {
            it.isAnyLocalAddress || it.isLoopbackAddress || it.isLinkLocalAddress || it.isSiteLocalAddress
        }
        if (good.isEmpty() || known[host] == good) return
        known[host] = good
        runCatching { store?.save(host, good.mapNotNull { it.hostAddress }) }
    }

    private fun fallback(host: String): List<InetAddress> {
        val saved = known[host]
            ?: runCatching { store?.load(host).orEmpty().mapNotNull(::literal) }.getOrDefault(emptyList())
        return (saved + listOfNotNull(literal(SERVER_IP))).distinct()
    }

    /** **رقمٌ لا اسم** — فلا يُسأل النظامُ عن نصٍّ فاسدٍ في المخزن. */
    private fun literal(ip: String): InetAddress? =
        if (IP.matches(ip)) runCatching { InetAddress.getByName(ip) }.getOrNull() else null

    companion object {
        /** **رقمُ خادمنا المعلن** (`docs/DEPLOY.md`) — لمن أوّلُ فتحةٍ له والأسماءُ صامتة. */
        const val SERVER_IP = "195.201.141.130"

        private val IP = Regex("""\d{1,3}(\.\d{1,3}){3}|[0-9a-fA-F:]*:[0-9a-fA-F:]+""")

        fun ours(host: String): Boolean {
            val h = host.lowercase()
            return h == "rahalgo.com" || h.endsWith(".rahalgo.com")
        }

        /** **واحدٌ للتطبيق كلّه** — فما عرفه نداءٌ عرفته الصورُ والخريطة. */
        val shared: RahalDns = RahalDns()
    }
}

/**
 * **بابُ التنزيل الخام** — بديلُ `URL.openConnection` الذي لا يعرف [RahalDns].
 *
 * يتبع التحويلاتِ (وبين http وhttps). **ومن ناداه يُغلق الردّ.**
 */
object RahalHttp {
    val client: OkHttpClient by lazy { OkHttpClient.Builder().dns(RahalDns.shared).build() }

    fun get(
        url: String,
        connectMs: Long = 15_000,
        readMs: Long = 30_000,
        range: String? = null,
    ): okhttp3.Response {
        val req = okhttp3.Request.Builder().url(url)
        if (range != null) req.header("Range", range)
        return client.newBuilder()
            .connectTimeout(connectMs, TimeUnit.MILLISECONDS)
            .readTimeout(readMs, TimeUnit.MILLISECONDS)
            .build()
            .newCall(req.build()).execute()
    }

    /** **الجسمُ كاملاً** — ويرمي على أيّ ردٍّ غيرِ ناجح. */
    fun bytes(url: String, connectMs: Long = 15_000, readMs: Long = 30_000): ByteArray =
        get(url, connectMs, readMs).use { r ->
            if (!r.isSuccessful) throw java.io.IOException("http ${r.code}")
            r.body.bytes()
        }
}
