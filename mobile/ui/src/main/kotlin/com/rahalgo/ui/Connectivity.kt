package com.rahalgo.ui

import android.content.Context
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import android.os.Handler
import android.os.Looper
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import com.rahalgo.design.Rahal
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/**
 * ══════════════════════════════════════════════════════════════════════
 * **الاتّصال — يُعرف قبل أن يُسأل عنه الخادم**
 * ══════════════════════════════════════════════════════════════════════
 *
 * (طلبُ المالك ٢٠٢٦-٠٨-١٨: «شاشةُ عدم توفّر إنترنت، أو في حال انقطع
 *
 *	الإنترنت عن التطبيق — أيضاً يجب أن تكون مركزيّةً بصورةٍ احترافيّةٍ
 *	جميلةٍ مناسبة».)
 *
 * # ما كان يقع
 *
 * **لا شيءَ يعرف حالَ الشبكة.** فمن انقطع عنه الإنترنتُ ينتظر النداءَ
 * حتّى ينتهي وقتُه، **ثمّ يقرأ «تعذّر الاتّصال بالخادم»** — فيظنّ أنّ
 * المنصّةَ معطّلةٌ وهو من فقد الشبكة.
 *
 * # ورايةٌ واحدةٌ ساكنة
 *
 * **لا يُسجَّل مراقبٌ لكلّ شاشة**: عشرُ شاشاتٍ تعني عشرةَ مراقبين
 * يوقظهم النظامُ معاً. **ويُسجَّل مرّةً عند الإقلاع ويبقى.**
 */
object Net {

    /** **أمتّصلٌ الآن؟** — ويبدأ متفائلاً. */
    var online by mutableStateOf(true)
        private set

    /**
     * **أيُجيب الخادم؟** — من نداءات التطبيق نفسِها (`ApiClient.onReach`).
     *
     * **والجهازُ قد يقول «متّصل» والخادمُ صامت** — شبكةٌ جوّالةٌ ضعيفة.
     * (`NET-STUCK`، رُئي على جهاز المالك: أرقامٌ قديمةٌ بلا أيّ علامة.)
     */
    var reachable by mutableStateOf(true)
        private set

    fun reportReach(ok: Boolean) {
        if (reachable != ok) reachable = ok
        // **وعلى الخيط الرئيس** — حيث تُكتب الحالُ وتُقرأ.
        main.post {
            tracker?.let {
                it.onServer(ok)
                online = it.online
                watchDoubt()
            }
        }
    }

    /** **سؤالُ خادمنا** — يُركّبه `Core`، وجوابُه يصل عبر [reportReach]. */
    @Volatile var probe: (suspend () -> Unit)? = null

    private val main = Handler(Looper.getMainLooper())
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main)
    private var tracker: NetTracker<Network>? = null
    private var doubt: Job? = null

    /**
     * **شبكةٌ لا يُصدّقها أندرويد يُسأل عنها خادمُنا** (قرارُ المالك ٢٠٢٦-١٢-١٢).
     *
     * **ويقف حين يُصدّقها أو تذهب أو يردّ الخادم** — فلا يُستنزف الجهاز.
     */
    private fun watchDoubt() {
        val needed = tracker?.let { it.doubtful && !it.online } == true
        if (!needed) {
            doubt?.cancel()
            doubt = null
            return
        }
        if (doubt?.isActive == true) return
        doubt = scope.launch {
            while (true) {
                probe?.let { ask ->
                    // **وفي نطاقٍ منفصل**: جوابُه يُلغي هذه الحلقة، فلا يُلغى النداءُ في منتصفه.
                    scope.launch(Dispatchers.IO) { runCatching { ask() } }.join()
                }
                delay(if (probe == null) 500L else PROBE_EVERY_MS)
            }
        }
    }

    private const val PROBE_EVERY_MS = 10_000L

    @Volatile private var wired = false

    /**
     * **يُنادى مرّةً في `onCreate`.**
     *
     * **ويبدأ بقراءة الحال لا بانتظار حدث**: `NetworkCallback` لا
     * تُنادى إن لم يتغيّر شيء، **فمن فتح تطبيقَه وهو مقطوعٌ لا يُبلَّغ
     * أبدا.**
     */
    fun install(context: Context) {
        if (wired) return
        wired = true
        val cm = context.applicationContext
            .getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager ?: return

        // **والقراءةُ الأولى هنا — خارجَ أيّ نداء**، فلا سباق. وهي ما
        // يجعل الفتحَ المقطوعَ صحيحاً: لا حدثَ يأتي إن لم يتغيّر شيء.
        val tracker = NetTracker<Network>(initialOnline = has(cm))
        online = tracker.online
        this.tracker = tracker

        // **والقدرةُ هي المقياسُ لا وجودُ الشبكة**: واي-فايٌ بلا إنترنت
        // **شبكةٌ موصولةٌ لا تُوصِّل** — `VALIDATED` هي ما يفرّق.
        val req = NetworkRequest.Builder()
            .addCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
            .build()

        // ══════════════════════════════════════════════════════════════
        // **وداخلَ النداء لا يُسأل النظام** (`P8-DEF-001`)
        // ══════════════════════════════════════════════════════════════
        //
        // **كان كلُّ نداءٍ يسأل `cm.activeNetwork`** — وأندرويد يحذّر
        // نصّاً: لا ضمانَ أن يكون الجوابُ حاليّاً. **فحين سقط الواي فاي
        // والبياناتُ معاً قرأ `onLost` شبكةً تزول بقدرتها القديمة**، فبقي
        // «متّصل» ولا حدثَ بعده يُصحّحه.
        //
        // **والآن يُحكَم بما جاء به الحدثُ نفسُه** (`NetTracker`).
        //
        // **ويُسلَّم النداءُ على الخيط الرئيس** — فتُكتب الحالُ حيث تُقرأ.
        runCatching {
            cm.registerNetworkCallback(
                req,
                object : ConnectivityManager.NetworkCallback() {
                    override fun onAvailable(network: Network) {
                        tracker.onAvailable(network)
                        online = tracker.online
                    }

                    override fun onLost(network: Network) {
                        tracker.onLost(network)
                        online = tracker.online
                        watchDoubt()
                    }

                    override fun onCapabilitiesChanged(n: Network, c: NetworkCapabilities) {
                        tracker.onCapabilitiesChanged(
                            n,
                            internet = c.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET),
                            validated = c.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED),
                        )
                        online = tracker.online
                        watchDoubt()
                    }
                },
                main,
            )
        }
    }

    /** **القراءةُ الأولى وحدَها** — ولا تُنادى داخلَ نداءِ شبكة. */
    private fun has(cm: ConnectivityManager): Boolean {
        val c = cm.getNetworkCapabilities(cm.activeNetwork) ?: return false
        return c.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) &&
            c.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED)
    }
}

/**
 * ══════════════════════════════════════════════════════════════════════
 * **شريطٌ ينزل من الأعلى — لا شاشةٌ تحجب ما بين يديه**
 * ══════════════════════════════════════════════════════════════════════
 *
 * # ولماذا شريطٌ لا شاشة
 *
 * **من انقطع عنه الإنترنتُ وهو يقرأ سلّتَه لا يريد أن تُمحى الشاشةُ من
 * أمامه** — ما جُلب لا يزال صالحاً للقراءة، **وحجبُه عقوبةٌ على عطبٍ
 * ليس منه.**
 *
 * **والشاشةُ الكاملةُ لحالٍ واحدة**: أن لا يكون هناك شيءٌ يُعرض أصلاً —
 * وتلك `OfflineScreen`.
 *
 * # ويعلو الرسالةَ الطافية
 *
 * **رسالةُ `Flash` تنصرف بعد ثوانٍ وهذا يبقى** — فلو تحته لَغطّته
 * لحظتَها، **ولو فوقه لَقفز الشريطُ حين تنصرف.**
 */
@Composable
fun NetBanner(modifier: Modifier = Modifier) {
    AnimatedVisibility(
        visible = !Net.online || !Net.reachable,
        enter = slideInVertically { -it },
        exit = slideOutVertically { -it },
        modifier = modifier,
    ) {
        Row(
            Modifier
                .fillMaxWidth()
                .background(Rahal.colors.danger)
                // **تحت شريط الحالة لا فوقه** (الفحصُ البصريّ ٢٠٢٦-١١-١١): كان النصُّ يُكتب فوق الساعة
                // والأيقونات — **والأحمرُ يمتدّ خلفها فيُقرأ شريطاً واحداً.**
                .statusBarsPadding()
                .padding(horizontal = 14.dp, vertical = Rahal.space.sm),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.Center,
        ) {
            Icon(
                painter = painterResource(R.drawable.ic_no_signal),
                contentDescription = null,
                tint = Color.White,
                modifier = Modifier.size(16.dp),
            )
            Spacer(Modifier.size(Rahal.space.sm))
            Text(
                text = stringResource(
                    if (!Net.online) R.string.net_offline_banner else R.string.net_unreachable_banner,
                ),
                color = Color.White,
                fontWeight = FontWeight.Bold,
                style = Rahal.type.button,
            )
        }
    }
}

/**
 * **شاشةُ الانقطاع الكاملة** — حين لا شيءَ يُعرض أصلا.
 *
 * **وزرُّ الإعادة يبقى ظاهراً وإن كان مقطوعاً**: من أعاد الاتّصالَ من
 * إعداداته **يريد أن يُجرّب بيده** ولا ينتظر أن يلتقط النظامُ التغيّر.
 */
@Composable
fun OfflineScreen(onRetry: (() -> Unit)? = null, modifier: Modifier = Modifier) {
    Column(
        modifier
            .fillMaxSize()
            .padding(ScreenPad),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        Box(
            Modifier
                .size(96.dp)
                .background(Rahal.colors.danger.copy(alpha = 0.10f), Rahal.shape.pill),
            contentAlignment = Alignment.Center,
        ) {
            Icon(
                painter = painterResource(R.drawable.ic_no_signal),
                contentDescription = null,
                tint = Rahal.colors.danger,
                modifier = Modifier.size(44.dp),
            )
        }
        Spacer(Modifier.height(20.dp))
        Text(
            text = stringResource(R.string.net_offline_title),
            fontWeight = FontWeight.Bold,
            style = Rahal.type.sectionTitle,
        )
        Spacer(Modifier.height(Rahal.space.sm))
        Text(
            text = stringResource(R.string.net_offline_body),
            color = Rahal.colors.inkMuted,
            textAlign = TextAlign.Center,
            style = Rahal.type.body,
            modifier = Modifier.fillMaxWidth(),
        )
        if (onRetry != null) {
            Spacer(Modifier.height(20.dp))
            RahalOutlineButton(onClick = onRetry) {
                Text(stringResource(R.string.act_retry))
            }
        }
    }
}

/**
 * ══════════════════════════════════════════════════════════════════════
 * **شاشةُ حالِ الحساب — لا شاشةُ انقطاع** (`CUST-DEF-007`)
 * ══════════════════════════════════════════════════════════════════════
 *
 * **حسابٌ مقيَّدٌ (٤٠٣ `forbidden`) يُقال له الحالُ صراحةً** — لا «لا يوجد
 * اتصال». **والخروجُ متاحٌ** ليدخل بحسابٍ آخر (يمرّ بحدِّ الجلسة الواحد
 * `CUST-DEF-009` فلا يتسرّب محلّيّ)؛ **وإعادةُ المحاولة** لمن رُفع عنه
 * القيدُ للتوّ.
 */
@Composable
fun AccountStateScreen(
    onLogout: () -> Unit,
    onRetry: (() -> Unit)? = null,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier
            .fillMaxSize()
            .padding(ScreenPad),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        Box(
            Modifier
                .size(96.dp)
                .background(Rahal.colors.danger.copy(alpha = 0.10f), Rahal.shape.pill),
            contentAlignment = Alignment.Center,
        ) {
            Icon(
                painter = painterResource(R.drawable.ic_no_signal),
                contentDescription = null,
                tint = Rahal.colors.danger,
                modifier = Modifier.size(44.dp),
            )
        }
        Spacer(Modifier.height(20.dp))
        Text(
            text = stringResource(R.string.account_state_title),
            fontWeight = FontWeight.Bold,
            style = Rahal.type.sectionTitle,
        )
        Spacer(Modifier.height(Rahal.space.sm))
        Text(
            text = stringResource(R.string.account_state_body),
            color = Rahal.colors.inkMuted,
            textAlign = TextAlign.Center,
            style = Rahal.type.body,
            modifier = Modifier.fillMaxWidth(),
        )
        Spacer(Modifier.height(20.dp))
        RahalOutlineButton(onClick = onLogout) {
            Text(stringResource(R.string.login_logout))
        }
        if (onRetry != null) {
            Spacer(Modifier.height(Rahal.space.sm))
            RahalOutlineButton(onClick = onRetry) {
                Text(stringResource(R.string.act_retry))
            }
        }
    }
}
