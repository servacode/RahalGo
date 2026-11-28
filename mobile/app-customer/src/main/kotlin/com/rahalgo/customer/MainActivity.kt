package com.rahalgo.customer

import com.rahalgo.ui.ShellViewModel
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.width
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DrawerValue
import androidx.compose.material3.Icon
import androidx.compose.material3.ModalDrawerSheet
import androidx.compose.material3.ModalNavigationDrawer
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.Scaffold
import androidx.compose.material3.rememberDrawerState
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.foundation.layout.RowScope
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.core.view.WindowCompat
import androidx.lifecycle.viewmodel.compose.viewModel
import com.rahalgo.design.Rahal
import com.rahalgo.design.RahalGoTheme
import com.rahalgo.ui.AppFrame
import com.rahalgo.ui.AskNotifyPermission
import com.rahalgo.ui.AuthGate
import com.rahalgo.ui.AuthViewModel
import com.rahalgo.ui.Crash
import com.rahalgo.ui.LastPoint
import com.rahalgo.ui.Locating
import com.rahalgo.ui.Drawer
import com.rahalgo.ui.Overlay
import com.rahalgo.ui.PointPicker
import com.rahalgo.ui.PagesViewModel
import com.rahalgo.ui.HelpRole
import com.rahalgo.ui.PlatformPages
import com.rahalgo.ui.ChatFab
import com.rahalgo.ui.ChatsScreen
import com.rahalgo.ui.ChatsViewModel
import com.rahalgo.ui.PlatformScreen
import com.rahalgo.ui.knowsKey
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.testTag
import com.rahalgo.ui.RahalNavLabelOnly
import com.rahalgo.ui.Avatar
import com.rahalgo.ui.InboxSheet
import com.rahalgo.ui.ThemeState
import com.rahalgo.ui.TopBar
import com.rahalgo.ui.anyCardEnabled
import com.rahalgo.ui.cardsBadge
import com.rahalgo.ui.WalletScreen
import com.rahalgo.ui.WalletViewModel
import com.rahalgo.ui.AccountScreen
import com.rahalgo.ui.AccountViewModel
import com.rahalgo.ui.Refresh
import com.rahalgo.ui.RahalNavTab
import com.rahalgo.ui.selectedAddress
import com.rahalgo.ui.DeliveryAddress
import com.rahalgo.ui.AddressHost
import com.rahalgo.ui.addressKindLabel
import com.rahalgo.map.PickPoint
import com.rahalgo.map.PickPointViewModel
import org.maplibre.android.geometry.LatLng
import com.rahalgo.customer.shop.ShopScreen
import com.rahalgo.customer.prizes.PrizesScreen
import com.rahalgo.customer.prizes.PrizesViewModel
import com.rahalgo.customer.shop.ShopViewModel
import com.rahalgo.customer.orders.OrdersScreen
import com.rahalgo.customer.orders.RateDialog
import com.rahalgo.customer.orders.OrdersViewModel
import com.rahalgo.customer.orders.HistoryScreen
import com.rahalgo.customer.custom.CustomScreen
import com.rahalgo.customer.custom.CustomViewModel
import com.rahalgo.customer.mine.MineScreen
import com.rahalgo.customer.mine.MineViewModel
import com.rahalgo.customer.cart.CartScreen
import com.rahalgo.customer.cart.CartViewModel
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import com.rahalgo.ui.rememberOverlay
import com.rahalgo.ui.rememberTheme
import com.rahalgo.ui.RahalButton
import kotlinx.coroutines.launch
import com.rahalgo.ui.CountBadge
import com.rahalgo.ui.DrawerGestures
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.ui.draw.clip
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.size

/**
 * ══════════════════════════════════════════════════════════════════════
 * **إقلاع تطبيق الزبون — الخطوة صفر**
 * ══════════════════════════════════════════════════════════════════════
 *
 * (قرارُ المالك ٢٠٢٦-٠٨-١٤: «البناءُ يجب أن يكون كخطوات، ما نبني كلَّ
 *  شيءٍ دفعةً واحدة».)
 *
 * # وما فيها اليوم
 *
 * **يُقلع · يُنشئ حساباً · يدخل · يُظهر اسمَه · يخرج.** ولا شيءَ غيرَ
 * ذلك — **والواجهةُ والمتاجرُ والسلّةُ خطواتٌ تليها.**
 *
 * # ولا شاشةَ دخولٍ كُتبت هنا
 *
 * **كلُّها من `:ui`** — الشاشةُ ومنطقُها والاستعادةُ والتسجيل. **وما
 * كُتب هنا ثلاثةُ أشياء**: عنوانُ الشاشة، وأنّ التسجيلَ معروض، وما
 * يُرى بعد الدخول.
 *
 * **وهذا هو الاختبار**: لو لزم أن يُكتب هنا منطقُ دخولٍ لَكان الرفعُ
 * ناقصا.
 */
class MainActivity : ComponentActivity() {

    /**
     * **الأرقامُ لاتينيّةٌ في كلّ نصٍّ من الموارد** — انظر `WesternDigits`.
     * (قرارُ المالك ٢٠٢٦-١٠-٠٣.)
     */
    override fun attachBaseContext(newBase: android.content.Context) {
        super.attachBaseContext(com.rahalgo.ui.WesternDigits.wrap(newBase))
    }

    /** **فتحةٌ جديدةٌ للتطبيق = نافذةٌ منبثقةٌ جديدة** — انظر `LaunchPopups`. */
    override fun onStart() {
        super.onStart()
        LaunchPopups.reset()
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        // **ومراقبُ الشبكة يُسجَّل مرّةً** — انظر `Net`: **مراقبٌ لكلّ
        // شاشةٍ يعني عشرةً يوقظهم النظامُ معاً.**
        com.rahalgo.ui.Net.install(this)
        // **وجالبُ الصور يُسجَّل بيدنا** — انظر `Images`: **R8 يحذف ما
        // يُكتشَف بـ`ServiceLoader`**، فتفشل كلُّ صورةٍ بعيدةٍ في نسخة
        // الإصدار وحدَها.
        com.rahalgo.ui.Images.install(this)
        // **وتقاريرُ الانهيار تبدأ قبل أوّل شاشة** — والسقوطُ في الإقلاع
        // أكثرُ ما يقع، **ومن بدأ التقاريرَ بعده لا يراه.**
        Crash.start(debug = BuildConfig.DEBUG)
        // **والنواةُ تُركَّب قبل أوّل شاشة** — `AuthViewModel` يصنعه
        // أندرويدُ لا نحن، **فيقرؤها من المُسجَّل.**
        Backend.of(this)
        // **والسلّةُ تُستعاد قبل أوّل شاشة** — (تصحيحُ المالك
        // ٢٠٢٦-٠٨-١٨: «يجب أن تحتفظ به حتّى بعد الخروج أو إعادة تشغيل
        // التطبيق»). **ومن نسي هذا النداءَ لا تُحفظ ولا يظهر خطأ.**
        com.rahalgo.customer.cart.Cart.install(this)
        // **وهويّةُ المحاولة تبقى بعد موت العمليّة** — انظر `Attempt.kt`.
        com.rahalgo.ui.Attempt.install(this)
        // ══════════════════════════════════════════════════════════════
        // **ورمزُ الدعوة يُقرأ قبل أوّل شاشة**
        // ══════════════════════════════════════════════════════════════
        //
        // **من الرابط إن فُتح به** — و**من المتجر إن نُزّل منه**:
        // **من نزّله ثمّ سجّل بلا رمزٍ لا يُنسب لمن دعاه**، ولا يأخذ
        // أحدُهما مكافأة.
        Invited.fromLink(this, intent)
        Invited.fromStore(this)
        // **ووجهةُ الإشعار تُقرأ قبل أوّل شاشة** — **وتُستهلَك مرّةً**
        // (`AN-02`): **ومن أدار جهازَه لا يُساق إلى العرض ثانيةً.**
        com.rahalgo.ui.Opened.from(intent)
        WindowCompat.getInsetsController(window, window.decorView)
            .isAppearanceLightStatusBars = true
        setContent { CustomerApp() }
    }

    /**
     * **ورابطٌ يصل والتطبيقُ مفتوح** — `singleTask` لا تُعيد إنشاءه،
     * **فبلا هذه يبقى `intent` القديمُ ويُقرأ رابطُ الأمس.**
     */
    override fun onNewIntent(intent: android.content.Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        Invited.fromLink(this, intent)
        // **وإشعارٌ يُنقر والتطبيقُ مفتوح** — **كالرابط سواءً بسواء.**
        com.rahalgo.ui.Opened.from(intent)
    }
}

@Composable
private fun CustomerApp() {
    // **والإطارُ من الوحدة** — السمةُ وشريطا النظام.
    // **لا أذوناتَ عند الإقلاع** (قرارُ المالك ٢٠٢٦-١١-١١، بعد جولة QA) — كان الموقعُ والإشعاراتُ يُطلبان
    // معاً على أوّل شاشةٍ قبل أن يفهم الزبونُ شيئاً. **الموقعُ يُطلب حين يفتح الخريطةَ أو يضغط «حدّد موقعي»**
    // (`mapPicker` أدناه)، **والإشعاراتُ بعد دخوله** (`AskNotifyPermission`). ومن مُنح الإذنَ سلفاً لا يتغيّر شيء.
    AppFrame(permissions = emptyList()) { theme, dark -> Signed(theme, dark) }
}

@Composable
private fun Signed(theme: ThemeState, dark: Boolean) {
    val vm: AuthViewModel = viewModel()
    // **ويُطفأ متى دخل** — وإلّا بقيت شاشةُ الدخول فوق حسابه.
    var asking by rememberSaveable { mutableStateOf(false) }
    LaunchedEffect(vm.user) { if (vm.user != null) asking = false }

    // ══════════════════════════════════════════════════════════════════
    // **ومن جاء برمزِ دعوةٍ يُفتح له التسجيلُ لا التصفّح**
    // ══════════════════════════════════════════════════════════════════
    //
    // **من ضغط رابطَ صديقه جاء ليُنشئ حسابا** — **ومن وقع على السوق
    // بحث عن «إنشاء حساب» بنفسه**، وأكثرُهم لا يبحث.
    //
    // **ولا يُفتح لمن له حسابٌ أصلا** — ولا بعد أن سجّل: **الرمزُ
    // يُمحى حين يُستعمل.**
    val ctx = LocalContext.current
    LaunchedEffect(vm.user, vm.restoring) {
        if (vm.restoring || vm.user != null) return@LaunchedEffect
        val code = Invited.code(ctx)
        if (code.isNotEmpty() && vm.signup == null) vm.openSignup(code)
    }
    LaunchedEffect(vm.user) { if (vm.user != null) Invited.clear(ctx) }

    // ══════════════════════════════════════════════════════════════════
    // **دخولُ QA — للتصحيح والتجهيز فقط** (`SR-QA`)
    // ══════════════════════════════════════════════════════════════════
    //
    // **تشغيلٌ آليٌّ حيٌّ بلا OTP يدويّ**: من أقلع بـ
    // `am start … --ez qa_login true` **يُسجَّل زبونُ QA** عبر بابِ التجهيز
    // (`/qa/session`). **ولا أثرَ في الإنتاج** (البابُ الخادميُّ يردّ 404)
    // **ولا في نسخة الإصدار** (`BuildConfig.DEBUG`).
    if (BuildConfig.DEBUG) {
        val act = ctx as? android.app.Activity
        LaunchedEffect(vm.restoring) {
            if (!vm.restoring && vm.user == null &&
                act?.intent?.getBooleanExtra("qa_login", false) == true
            ) {
                vm.qaLogin()
            }
        }
    }

    // ══════════════════════════════════════════════════════════════════
    // **وإذنُ الإشعارات يُطلب بعد الدخول** — انظر `AskNotifyPermission`.
    // ══════════════════════════════════════════════════════════════════
    //
    // (تدقيقُ الجاهزيّة ٢٠٢٦-٠٨-١٩.)
    //
    // **ولا يُطلب من ضيف**: لا طلباتِ له تُتابَع، **ونافذةٌ تظهر قبل
    // أن يفهم التطبيقَ تُرفض** — والرفضُ لا يُعاد سؤالُه.
    AskNotifyPermission(enabled = vm.user != null)

    // ══════════════════════════════════════════════════════════════════
    // **ويُسجَّل الجهازُ للدفع بعد الدخول** — انظر `ui/Push.kt`.
    // ══════════════════════════════════════════════════════════════════
    //
    // (سؤالُ المالك ٢٠٢٦-٠٨-١٩: «المفروض يصل إشعارٌ لو التطبيق مغلق
    //  صحيح؟» — وكان الجوابُ حينها: لا.)
    //
    // **ومفتاحُه معرّفُ الحساب لا رايةُ «داخل»** — **ومن بدّل حسابَه
    // على الجهاز نفسِه** يُسجَّل من جديد، **وإلّا بقيت أخبارُ الأوّل
    // تصل الثاني.**
    com.rahalgo.ui.RegisterPush(userId = vm.user?.id)

    // ══════════════════════════════════════════════════════════════════
    // **والرجوعُ يعود خطوةً — لا يُخرج من التطبيق**
    // ══════════════════════════════════════════════════════════════════
    //
    // (شكوى المالك ٢٠٢٦-٠٨-١٤: «زرُّ الرجوع يخرج من التطبيق… المفروض
    //  يعود إلى التسوّق».)
    //
    // **وشاشاتُ الدخول تُبدَّل بالغلاف كلِّه لا تُفتح فوقه** —
    // **وأندرويد لا يعرف أنّ بينها ترتيبا**: يرى شاشةً واحدةً فيُغلق
    // التطبيق.
    //
    // **والدرجات**: التسجيلُ ← الدخولُ ← التسوّق ← خارج.
    //
    // **ولا يُلتقط الرجوعُ في التسوّق** — من أراد أن يخرج يخرج:
    // **تطبيقٌ لا يُغلق بزرّ الرجوع يُقرأ معلَّقا.**
    BackHandler(enabled = vm.signup != null) {
        // **ومن رجع من التسجيل انتهى شرحُه** (`SignupGuide`) — كزرّ الرجوع في الشاشة.
        com.rahalgo.ui.SignupGuide.shared.finish()
        vm.closeSignup()
    }
    BackHandler(enabled = vm.reset != null) { vm.closeReset() }
    BackHandler(enabled = asking && vm.signup == null && vm.reset == null) {
        asking = false
    }

    // ══════════════════════════════════════════════════════════════════
    // **والبوّابةُ من الوحدة** — وترتيبُ حالاتها واحدٌ في الثلاثة
    // ══════════════════════════════════════════════════════════════════
    //
    // **والزبونُ وحدَه له «ضيف»**: يتصفّح السوقَ قبل أن يدخل، **والدخولُ
    // عند أوّل ما يخصّه.**
    AuthGate(
        vm = vm,
        signup = true,
        // **وشاشةُ التحديث الإجباريّ من حيث ثُبِّت** (قرارُ المالك ٢٠٢٦-١٠-٢١): زرُّ غوغل بلاي
        // لمن ثبّت منه، **وصفحةُ تنزيلنا للجميع** — لا صفحةَ «/app» العامّة.
        updateShowPlay = com.rahalgo.ui.installedFromPlay(androidx.compose.ui.platform.LocalContext.current),
        updateFallbackUrl = com.rahalgo.customer.update.UpdateOffer.DOWNLOAD_PAGE,
        asking = asking,
        // **ونماذجُه تعبر الدخول** — يتصفّح ضيفاً ثمّ يدخل فيجد ما كان فيه.
        // **وجلسةٌ ماتت تُسقطه ضيفاً** (`SessionEnd`) وسلّتُه ووصلتُه تُمسحان في
        // بابِ خروجه، **ويرى السببَ حين يفتح الدخول.**
        sessionScoped = false,
        // **والدخولُ للزائر داخل «حسابي» والشريطُ باقٍ** (قرارُ المالك ٢٠٢٦-١٠-١٦).
        guestOwnsAuth = true,
        onSignedIn = {
            SignedIn(
                theme = theme,
                dark = dark,
                guest = false,
                onLogout = vm::logout,
                onAskLogin = { asking = true },
            )
        },
        guest = {
            SignedIn(
                theme = theme,
                dark = dark,
                guest = true,
                onLogout = vm::logout,
                onAskLogin = { asking = true },
                authPane = { com.rahalgo.ui.AuthPanes(vm) },
            )
        },
    )
}

/**
 * ══════════════════════════════════════════════════════════════════════
 * **ما يُرى بعد الدخول — القائمةُ وما تفتحه**
 * ══════════════════════════════════════════════════════════════════════
 *
 * **والقائمةُ من الوحدة** (`ui.Drawer`) وبنودُ المنصّة معها — **ولم
 * يُكتب هنا سطرٌ من رسمها.**
 *
 * **و«ما يخصّني» فارغةٌ الآن بأمر المالك** (٢٠٢٦-٠٨-١٤) — فلا تظهر
 * مجموعتُها أصلاً: **عنوانُ مجموعةٍ بلا بنودٍ تحته يُقرأ عطبا.**
 */
@Composable
private fun SignedIn(
    theme: ThemeState,
    dark: Boolean,
    /**
     * **يتصفّح ولم يدخل بعد.**
     *
     * **ويرى السوقَ وصفحاتِ المنصّة** — **وما يخصّه يطلب حسابا**: لا
     * طلباتٍ لمن لا حسابَ له، ولا مفضّلةَ تُحفظ.
     */
    guest: Boolean,
    onLogout: () -> Unit,
    onAskLogin: () -> Unit,
    /** **أبوابُ الدخول للزائر داخل «حسابي»** (٢٠٢٦-١٠-١٦) — والشريطُ تحتها. */
    authPane: (@Composable () -> Unit)? = null,
) {
    val pagesVm: PagesViewModel = viewModel()
    val shell: ShellViewModel = viewModel()
    // **ومن دخل يبدأ غلافُه عملَه** — الرصيدُ والشارةُ والوصلةُ الحيّة.
    // **ومن خرج يُحدّ غلافُه** — `CUST-DEF-004`: تُوقَف الوصلةُ وتُمحى حالُ
    // الحساب، فلا يرثها الحسابُ التالي (والسلّةُ والوصلةُ يمحوهما
    // `AppCore.afterLogout` كذلك، وهذا الحدُّ الثاني للحالِ داخل الغلاف).
    LaunchedEffect(guest) { if (!guest) shell.wake() else shell.reset() }
    val walletVm: WalletViewModel = viewModel()
    val accountVm: AccountViewModel = viewModel()
    val pickVm: PickPointViewModel = viewModel()
    val shopVm: ShopViewModel = viewModel()
    // **جوائز رحّال غو** — واحدٌ للتطبيق: شارةُ زرّ الهديّة في السوق وشاشتُها تقرآن حالاً واحدة.
    val prizesVm: PrizesViewModel = viewModel()
    LaunchedEffect(guest) { if (guest) prizesVm.reset() else prizesVm.load() }
    val ordersVm: OrdersViewModel = viewModel()
    val customVm: CustomViewModel = viewModel()
    val mineVm: MineViewModel = viewModel()
    val chatsVm: ChatsViewModel = viewModel()
    // **وحديثُ الطلب الجاري** — انظر `LiveChatViewModel`.
    val liveChat: com.rahalgo.customer.chat.LiveChatViewModel = viewModel()
    val cartVm: CartViewModel = viewModel()
    // **ومدنُ المنصّة** — تُجلب مرّةً ويُبنى عليها موضعُ التصفّح.
    val citiesVm: CitiesViewModel = viewModel()
    // **وورقةُ اختيار المدينة مفتوحةٌ أو لا** — و`rememberSaveable`
    // لأنّ دورانَ الجهاز لا يُغلق ما فتحه صاحبُه.
    var cityOpen by rememberSaveable { mutableStateOf(false) }

    // ══════════════════════════════════════════════════════════════════
    // **ومن أين يتسوّق — يُعرف بلا سؤال**
    // ══════════════════════════════════════════════════════════════════
    //
    // (قرارُ المالك ٢٠٢٦-٠٨-٢٠: «مو معقول شخصٌ بالشام يطلب من الرقّة»،
    //  و«نحدّد عنوانَه تلقائيّاً».)
    //
    // **والنبضةُ تُطلق حين تتغيّر النقطةُ وحدَها** — انظر `CityGate`:
    // كلُّ شاشةٍ تصفّحٍ تسمعها فتُعيد سؤالَها، **وسوقٌ يبقى على مدينةٍ
    // غادرها صاحبُه يعرض ما لا يصله.**
    CityGate(
        address = selectedAddress(accountVm.state.addresses),
        cities = citiesVm.cities,
    ) { Refresh.bump() }

    // ══════════════════════════════════════════════════════════════════
    // **والخريطةُ تُعطى من هنا — مرّةً لثلاث شاشات**
    // ══════════════════════════════════════════════════════════════════
    //
    // **`:ui` لا تعرف الخريطة** — **ولو عرفتها لَحملها كلُّ تطبيقٍ
    // معه**، وفيهم من لا خريطةَ له.
    //
    // **وثلاثُ شاشاتٍ تسأل عن موضع**: الحسابُ والسلّةُ والطلبُ الخاصّ.
    // **وثلاثُ نسخٍ من هذا اللمبدا تفترق يومَ تُزاد رايةٌ لإحداها.**
    // **والسياقُ يُقرأ هنا لا داخلَ اللمبدا** — `context` في هذه الدالّة
    // يُعرَّف بعدَه، **و`context(...)` في كوتلن كلمةٌ محجوزةٌ للمُعامِلات
    // السياقيّة** فيُقرأ نداءَ دالّةٍ لا متغيّرا.
    val ctx = LocalContext.current

    // **وطالبُ الإذن يُعرَّف قبل من يستعمله** — يستعمله زرُّ «موقعي»
    // في `mapPicker` وأثرُ الإقلاع معاً.
    // ══════════════════════════════════════════════════════════════════
    // **وحالُ «موقعي» تعيش مع الشاشة** (`MLW-02`، ٢٠٢٦-٠٩-١٥)
    // ══════════════════════════════════════════════════════════════════
    //
    // **وكان الزرُّ ينادي ويمضي** — **فمن رُفض إذنُه أو أطفأ خدمتَه
    // ضغطه فلم يقع شيءٌ ولا رسالة**، **ثمّ ضغطه خمساً.**
    val locating = remember { Locating() }

    val askHere = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestPermission(),
    ) { ok ->
        if (ok) {
            Here.refresh(ctx, locating)
        } else {
            // **ومن رفض يُقال له** — **ولا يُترَك أمام زرٍّ صامت.**
            // **والرفضُ النهائيُّ يُميَّز عن العاديّ** (`CUST-DEF-006`):
            // النهائيُّ لا يُعاد طلبُه (حلقةٌ صامتة) بل يُفتَح له الإعدادات.
            locating.failed(
                (ctx as? android.app.Activity)?.let { Here.deniedProblem(it) }
                    ?: Locating.Problem.PERMISSION_DENIED,
            )
        }
    }

    val mapPicker: PointPicker = { onPick, onCancel ->
        // **الموقعُ يُسأل حين تُفتح الخريطةُ لتحديد عنوان** — مرّةً واحدةً (أندرويد يُقفل الإذنَ بعد رفضين)؛
        // وبعدها زرُّ «موقعي» يسأل بنفسه كما كان.
        LaunchedEffect(Unit) {
            val prefs = ctx.getSharedPreferences("rahalgo", android.content.Context.MODE_PRIVATE)
            if (!Here.granted(ctx) && !prefs.getBoolean("asked_loc_map_v1", false)) {
                prefs.edit().putBoolean("asked_loc_map_v1", true).apply()
                askHere.launch(android.Manifest.permission.ACCESS_FINE_LOCATION)
            }
        }
        PickPoint(
            start = LastPoint.value?.let { LatLng(it.lat, it.lng) },
            vm = pickVm,
            onPick = { at, name -> onPick(at.latitude, at.longitude, name) },
            onCancel = onCancel,
            // ══════════════════════════════════════════════════════
            // **وأيقونةُ «موقعي» تطلب الإذنَ إن لم يكن**
            // ══════════════════════════════════════════════════════
            //
            // (طلبُ المالك ٢٠٢٦-٠٨-١٨ للزرّ · وبلاغُه ٢٠٢٦-٠٨-٢٥
            //  لصمته.)
            //
            // **وكانت تنادي `Here.refresh` مباشرةً** — وهي تفحص
            // الإذنَ فترجع صامتةً إن لم يكن. **فيُضغط الزرُّ ولا يقع
            // شيءٌ ولا رسالة**، ويظنّ الزبونُ التطبيقَ معطّلاً.
            //
            // **وزرٌّ لا يعمل يجب أن يقول لماذا** — أو يُصلح نفسَه.
            // وهذا يُصلح نفسَه: يطلب ما ينقصه.
            onLocate = {
                if (Here.granted(ctx)) Here.refresh(ctx, locating)
                else askHere.launch(android.Manifest.permission.ACCESS_FINE_LOCATION)
            },
            // ══════════════════════════════════════════════════════
            // **وحالُ التحديد تُرسَم** (`MLW-02`)
            // ══════════════════════════════════════════════════════
            //
            // **فالزرُّ يدور ما دام النداءُ قائماً** — **وجوابٌ في
            // اللحظة**، **والتعذّرُ يُقال بسببه.**
            locating = locating,
        )
    }

    // **والسلّةُ تُفتح فوق التبويب** — ويُرجع منها إليه.
    val drawer = rememberDrawerState(DrawerValue.Closed)
    val scope = rememberCoroutineScope()
    val overlay = rememberOverlay { key -> knowsKey(CUSTOMER_ITEMS, key) }
    val context = LocalContext.current
    // **رابطُ فيديو الشرح من المحرّك** — فارغٌ حتّى يُنشر، فلا يظهر بندُه (٢٠٢٦-١٠-٠٩).
    var tutorialUrl by androidx.compose.runtime.remember { androidx.compose.runtime.mutableStateOf("") }
    androidx.compose.runtime.LaunchedEffect(Unit) {
        tutorialUrl = runCatching { com.rahalgo.ui.AppCore.get().auth.platform().customerTutorialUrl.trim() }
            .getOrDefault("")
    }
    // **والتبويبُ يبقى بعد دوران الجهاز** — من كان في طلباته لا يُردّ
    // إلى التسوّق لأنّه أمال هاتفَه.
    var tab by rememberSaveable { mutableStateOf(Tab.Shop) }
    // **ومن خرج من حسابه وهو في «طلباتي» يُردّ إلى التسوّق** — **وإلّا
    // بقي في تبويبٍ لا زرَّ له في الشريط.**
    LaunchedEffect(guest) {
        // **وللزائر «تسوق» و«حسابي» وحدهما** (قرارُ المالك ٢٠٢٦-١٠-١٦).
        if (guest && tab != Tab.Shop && tab != Tab.Account) tab = Tab.Shop
    }
    // **وما يطلب حساباً يفتح «حسابي» والشريطُ باقٍ** — لا بوّابةً فوق التطبيق كلِّه.
    val askLogin: () -> Unit = if (guest && authPane != null) {
        { tab = Tab.Account; overlay.clear() }
    } else {
        onAskLogin
    }

    // ══════════════════════════════════════════════════════════════════
    // **وإذنُ الموقع يُطلب عند فتح «حسابي» — لا عند الإقلاع**
    // ══════════════════════════════════════════════════════════════════
    //
    // **إذنٌ يُطلب في أوّل شاشةٍ بلا سببٍ ظاهرٍ يُرفض** — ومن رفضه
    // مرّتين أُغلق البابُ في أندرويد ولا يُفتح إلّا من الإعدادات.
    //
    // **وهنا سببُه أمام عينه**: يحفظ عنواناً فيريد نقطته.

    // ══════════════════════════════════════════════════════════════════
    // **والإذنُ يُطلب عند أوّل فتحةٍ — مرّةً واحدةً في عمر التطبيق**
    // ══════════════════════════════════════════════════════════════════
    //
    // (قرارُ المالك ٢٠٢٦-٠٨-٢٥: «الأذونات يجب أن تُطلب أوّلَ فتح
    //  التطبيق، بحيث لا يُفاجأ الشخصُ بخيارٍ لا يعمل بسبب الأذونات».)
    //
    // # وما كان قبله ولماذا سقط
    //
    // **كان يُطلب عند فتح «حسابي» وحدَه** — وسببُه مكتوبٌ أعلاه: إذنٌ
    // بلا سببٍ ظاهرٍ يُرفض.
    //
    // **لكنّ القياسَ على جهاز المالك (نسخةُ المتجر، ٢٠٢٥-٠٨-٢٥) كشف
    // ثمنَه**: يفتح الزبونُ الخريطةَ ليحدّد عنوانَه، **فيضغط زرَّ
    // «موقعي» فلا يقع شيءٌ ولا رسالة** — لأنّ `Here.refresh` تفحص
    // الإذنَ فترجع صامتة. **فيذهب إلى «حسابي» ليظهر الإذنُ ثمّ يعود.**
    //
    // **وزرٌّ يموت صامتاً أسوأُ من إذنٍ يُطلب مبكّراً.**
    //
    // # ومرّةً واحدةً لا مع كلّ إقلاع
    //
    // **وأندرويد يُغلق البابَ بعد رفضين** — فمن سُئل وأبى لا يُسأل
    // ثانيةً عند كلّ فتحة. **والعلامةُ تُحفظ فلا يُستنزف الرفضُ الثاني
    // في إقلاعٍ لم ينتبه له صاحبُه.**
    // **والسؤالُ انتقل إلى `AppFrame`** (٢٠٢٦-٠٨-٢٦) — فيُطرح على
    // الأربعة لا على الزبون وحدَه. **وهنا يبقى قراءةُ الموضع لمن
    // مُنح الإذنَ سلفا.**
    //
    // **ولا يُسأل هنا ثانيةً**: نافذتان في إقلاعٍ واحدٍ تُربكان،
    // **والثانيةُ تُرفض بلا قراءةٍ لأنّ اليدَ ما زالت على الزرّ.**
    LaunchedEffect(Unit) {
        if (Here.granted(context)) Here.refresh(context)
    }

    // ══════════════════════════════════════════════════════════════════
    // **وحالُ الاستقبال تُجدَّد عند كلّ عودةٍ ذاتِ بال** (`PH-28`)
    // ══════════════════════════════════════════════════════════════════
    //
    // **ومن فتح التطبيقَ في الخامسة والدوامُ ينتهي السادسةَ ثمّ تركه
    // في الخلفيّة وعاد في الثامنة** — **يرى حالاً عمرُها ثلاثُ ساعات**،
    // فيملأ سلّةً ليُردّ في آخرها.
    //
    // **ولا نداءَ في كلّ عودةٍ مهما قصرت** — **من بدّل تطبيقاً لثانيةٍ
    // وعاد لا يحتاج نداءً**، **والشرطُ في `Serving.stale`.**
    //
    // **والمراقبُ يُنزَع عند الخروج** (`onDispose`) — **ومراقبٌ يبقى
    // يمسك الشاشةَ بعد موتها.**
    val owner = androidx.compose.ui.platform.LocalLifecycleOwner.current
    // **مُوقِّتُ الحدّ يُربَط بنطاق التطبيق** (Batch 5) — عليه ينام حتّى أقربِ حدّ.
    LaunchedEffect(Unit) { BoundaryScheduler.bind(scope) }
    DisposableEffect(owner) {
        val obs = androidx.lifecycle.LifecycleEventObserver { _, event ->
            // **وفي الخلفيّة يُلغى مؤقّتُ الحدّ** — لا نومٌ لشاشةٍ لا تُرى.
            if (event == androidx.lifecycle.Lifecycle.Event.ON_STOP) {
                BoundaryScheduler.onBackground()
            }
            if (event == androidx.lifecycle.Lifecycle.Event.ON_RESUME) {
                // **وعند العودة يُسلَّح المؤقّتُ ثانيةً** — والتجديدُ الإجباريُّ
                // أدناه يُعيد `syncPlatform`/`syncZone` فيُضبَط على أقربِ حدٍّ حاليّ.
                BoundaryScheduler.onForeground()
                // **والعودةُ تُجدّد كلَّ شاشة** (٢٠٢٦-١٠-٠٦) — ما وقع والتطبيقُ في الخلفيّة لم تحمله
                // الوصلة، **فيُسأل المحرّكُ مرّةً عند الرجوع.**
                shell.refresh()
                com.rahalgo.ui.Refresh.bump()
                // **العودةُ إلى الواجهة تُصحّح الإتاحةَ دائماً** (Batch 3b، تصحيحُ
                // المالك ٢): تجديدٌ إجباريٌّ يتجاوز عمرَ الدقيقتين — فالعائدُ لا يرى
                // حالاً شائخةً أبداً، بلا إعادة فتحٍ يدويّة. (والعمرُ يبقى للاستطلاع الروتينيّ.)
                Serving.refresh(scope, force = true)
                // **والعودةُ من الإعدادات بالإذن تُنعش «موقعي»** (`CUST-DEF-006`):
                // من فُتحت له صفحةُ الإعدادات بعد رفضٍ (نهائيٍّ أو عاديّ) فمنح
                // الإذنَ وعاد — يُلتقَط الإذنُ فوراً، فلا يبقى أمام لافتةِ
                // «رُفض نهائيّاً» أو زرٍّ لا يعمل.
                val p = locating.problem
                if ((p == Locating.Problem.PERMISSION_PERMANENT ||
                        p == Locating.Problem.PERMISSION_DENIED) && Here.granted(context)
                ) {
                    Here.refresh(context, locating)
                }
                // **ومن عاد من الإعدادات وقد شغّل الموقع** (قرارُ المالك ٢٠٢٦-١٠-٢١) — كان
                // الإذنُ وحده يُلتقَط، **فيبقى أمام «الموقع مطفأ» حتّى يغلق التطبيق.**
                if (p == Locating.Problem.SERVICE_OFF && com.rahalgo.ui.locationServiceEnabled(context)) {
                    Here.refresh(context, locating)
                }
            }
        }
        owner.lifecycle.addObserver(obs)
        onDispose { owner.lifecycle.removeObserver(obs) }
    }
    // **ومن شغّل الموقعَ من الشريط العلويّ وهو في أيّ شاشة** (قرارُ المالك ٢٠٢٦-١٠-٢١) —
    // لا يمرّ بـ`ON_RESUME`، **فيُسمَع مفتاحُ الموقع نفسُه** ويُعاد التحديدُ مرّة.
    com.rahalgo.map.LocationServiceEffect {
        if (locating.problem == Locating.Problem.SERVICE_OFF) Here.refresh(context, locating)
    }

    // **إشارةُ اللوحة اللحظيّة وعودةُ الوصلة تُصحّحان حالَ المنصّة** (Batch 3b):
    // `Refresh.tick` يرتفع عند حدثٍ حيّ من `TopicCatalog` وعند عودةِ الوصلة
    // (`ShellViewModel`)، فتُجدَّد `Serving` إجباريّاً بلا انتظار العمر. **وإتاحةُ
    // النقطة تُجدَّد في شاشتها** (Shop/Cart تستمعان لـ`Refresh.tick` كذلك).
    LaunchedEffect(Unit) {
        com.rahalgo.ui.Refresh.tick.collect { Serving.refresh(scope, force = true) }
    }

    // **والختمُ يصل حيّاً** (قرارُ المالك ٢٠٢٦-١١-٢٧): كلُّ نبضةٍ (ومنها إشارةُ `loyalty` عند التسليم)
    // تُعيد قراءةَ البطاقتين، فتتبدّل شارةُ «اربح مجاناً» وصفحةُ «بطاقاتي» المفتوحةُ بلا إعادة فتح.
    LaunchedEffect(guest) {
        if (!guest) com.rahalgo.ui.Refresh.tick.collect { Loyalty.refresh(scope) }
    }

    // **والطرفُ الآخر** (قرارُ المالك ٢٠٢٦-١١-٢٨): «لديك أمانة/طلب بانتظار ردّك» تُقرأ عند الفتح وكلَّ نبضةٍ
    // (ومنها إشارةُ `party_orders` الحيّة)؛ والضيفُ لا شيءَ له.
    LaunchedEffect(guest) {
        if (guest) {
            com.rahalgo.customer.live.Party.clear()
        } else {
            com.rahalgo.ui.Refresh.tick.collect { com.rahalgo.customer.live.Party.refresh(scope) }
        }
    }

    // **مبلغُ «ادعُ صديقاً» لصاحب الحساب** — والضيفُ لا يُعرض له شيء (٢٠٢٦-١٠-٣٠).
    LaunchedEffect(guest) {
        InviteNudge.load(context)
        if (guest) InviteNudge.clear() else InviteNudge.refresh(scope)
    }

    LaunchedEffect(tab, guest) {
        // **وفتحُ «حسابي» فرصةٌ ثانية** — لمن مُنح الإذنَ من الإعدادات
        // بعد رفضه، **فيُقرأ موضعُه بلا أن يُسأل ثانية.**
        if (guest || tab != Tab.Account) return@LaunchedEffect
        if (Here.granted(context)) Here.refresh(context)
    }

    // **والرجوعُ من القائمة يغلقها — لا يُخرج من التطبيق.**
    // (كُشف بالقياس في تطبيق السائق ٢٠٢٦-٠٨-١٤، **فلا يُعاد هنا.**)
    BackHandler(enabled = drawer.isOpen) { scope.launch { drawer.close() } }
    BackHandler(enabled = tab == Tab.Cart && !drawer.isOpen) { tab = Tab.Shop }


    // ══════════════════════════════════════════════════════════════════
    // **ومضيفُ العنوان يُركَّب مرّةً — والشاشاتُ تناديه ولا تبنيه**
    // ══════════════════════════════════════════════════════════════════
    //
    // (طلبُ المالك ٢٠٢٦-٠٨-١٨: «المفروض تصير طريقةُ الخريطة مركزيّة مشان
    //  ما نظلّ نبنيها بكلّ هالصفحات… مركزيّ ونستدعيها».)
    //
    // **وأربعُ شاشاتٍ كانت تسأل السؤالَ نفسَه** — الشريطُ و«حسابي»
    // والطلبُ الخاصُّ والسلّة، **وكلٌّ تحمل رايتَها وتفتح لوحتَها.**
    //
    // **وقبل الدرج والهيكل** — صفحةُ الخريطة تملأ الشاشة، **وشريطٌ
    // علويٌّ فوقها يجعلها جزءاً من شاشةٍ أخرى.**
    // **وصفحةُ «عنوان التوصيل» الواحدة** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — للإضافة والتعديل،
    // **واختيارُ المحفوظ يبقى في لوحة `AddressHost`.**
    if (DeliveryAddress.editing.isNotEmpty()) {
        com.rahalgo.customer.address.AddressPage(
            vm = accountVm,
            existing = accountVm.state.addresses.firstOrNull { it.id == DeliveryAddress.editing },
            selectNew = DeliveryAddress.fromSheet,
            onDone = { DeliveryAddress.close() },
        )
        return
    }
    if (AddressHost(accountVm, mapPicker)) return

    ModalNavigationDrawer(
        drawerState = drawer,
        // ══════════════════════════════════════════════════════════════
        // **ولا تُفتح بالسحب — بالزرّ وحدَه**
        // ══════════════════════════════════════════════════════════════
        //
        // **(بلاغُ المالك ٢٠٢٦-٠٩-٠١:** «عند سحب الخريطة تُفتح القائمةُ
        // الجانبيّة — بكلّ التطبيقات».)
        //
        // **وحافّةُ الشاشة تلتقط السحبَ قبل الخريطة** — فمن حرّك
        // الخريطةَ يميناً فتح الدرجَ على نفسه، **ومن أراد أن يزيح
        // الدبّوسَ وجد قائمةً.**
        //
        // **والخريطةُ في الأربعة**: ملتقطُ النقطة في كلٍّ منها، والرحلةُ
        // في السائق. **فالتعطيلُ عامٌّ لا مشروط** — وشرطٌ يُكتب لكلّ
        // شاشةٍ يُنسى في الشاشة الخامسة.
        //
        // **ولا يُفقَد باب**: زرُّ «القائمة» في الشريط العلويّ في
        // التطبيقات كلِّها — **وهو أوضحُ من إيماءةٍ لا يعرفها إلّا من
        // جرّبها.**
        // ══════════════════════════════════════════════════════════════
        // **وتُفتَح بالسحب — إلّا وخريطةٌ تفاعليّةٌ حاضرة** (`DWR`، ٢٠٢٦-٠٩-١٤)
        // ══════════════════════════════════════════════════════════════
        //
        // **وكانت مُعطَّلةً عامّاً** بعد بلاغ المالك ٢٠٢٦-٠٩-٠١ («عند سحب
        // الخريطة تُفتح القائمةُ الجانبيّة») — **وسببُ التعميم مكتوبٌ
        // ومحقّ**: «شرطٌ يُكتب لكلّ شاشةٍ يُنسى في الشاشة الخامسة».
        //
        // **فصار الشرطُ واحداً في الوحدة المشتركة** (`DrawerGesturePolicy`)
        // **وتُعلنه الخريطةُ نفسُها** (`MapGestureLock` في `MapCanvas`
        // و`PickPoint`) — **فمن أضاف شاشةً سادسةً بخريطةٍ نال القفلَ بلا
        // أن يكتب سطراً.**
        //
        // **والدرجُ المفتوحُ يبقى قابلاً للإغلاق بالسحب** — **فلا يُحبَس
        // أحدٌ بدرجٍ لا يُغلَق**، **والخريطةُ خلفَ حاجبٍ حينها فلا تنازع.**
        gesturesEnabled = DrawerGestures.enabledFor(drawer),
        drawerContent = {
            // **والدرجُ رفيعٌ لا عريض** — عرضُ `ModalDrawerSheet`
            // الافتراضيُّ ٣٦٠، وهو نصفُ الشاشة.
            // **وصار ٢٨٠ أو ٨٠٪ من العرض — الأصغرُ بينهما** (تدقيقُ التصميم ٢٠٢٦-١٠-٢٧):
            // ٢٠٠ كانت تقصّ «الشكاوى والبلاغات» و«شرح التطبيق بالفيديو» وسطرَ المدينة.
            com.rahalgo.ui.AppDrawerSheet {
                Drawer(
                    profile = if (guest) null else com.rahalgo.ui.drawerProfile(accountVm, com.rahalgo.ui.R.string.drawer_role_customer),
                    // **والضيفُ يرى المنصّةَ والقانونيّةَ وحدَهما** —
                    // **وبنودٌ تُعرض لتقول «تحتاج حساباً» تُطيل القائمةَ
                    // ولا تُفيد.**
                    // **و«ادعُ صديقاً» أوّلُ سطرٍ ملوّنٍ فوق القائمة** (٢٠٢٦-١٠-٣٠) — فلا تتكرّر فيها.
                    items = (if (guest) emptyList() else CUSTOMER_ITEMS.filter { it.key != CustomerItems.INVITE }) +
                        (if (tutorialUrl.isNotBlank()) listOf(TUTORIAL_ITEM) else emptyList()) +
                        PlatformPages.items,
                    onPick = { item ->
                        if (item.key == CustomerItems.TUTORIAL) {
                            runCatching {
                                context.startActivity(
                                    android.content.Intent(android.content.Intent.ACTION_VIEW, android.net.Uri.parse(tutorialUrl))
                                        .addFlags(android.content.Intent.FLAG_ACTIVITY_NEW_TASK),
                                )
                            }
                        } else if (item.key == CustomerItems.ADDRESSES) {
                            DeliveryAddress.open()
                        } else {
                            overlay.show(Overlay.Menu(item.key))
                        }
                        scope.launch { drawer.close() }
                    },
                    onLogout = if (guest) askLogin else onLogout,
                    dark = dark,
                    onTheme = { theme.toggle(dark) },
                    logoutLabel = if (guest) R.string.guest_enter else null,
                    // ══════════════════════════════════════════════════
                    // **ومن أيّ مدينةٍ يتسوّق — يُقال قبل أن يُسأل**
                    // ══════════════════════════════════════════════════
                    //
                    // (قرارُ المالك ٢٠٢٦-٠٨-٢٠.)
                    //
                    // **ومن لم يجد مطعمَه يسأل «أين ذهب؟»** — **ولا
                    // جوابَ في شاشةٍ لا تقول من أين تعرض.**
                    //
                    // **ولا يُرسم قبل أن تصل المدن** — **وسطرٌ يقول
                    // «لم تُحدَّد» ثمّ يتبدّل بعد ثانيةٍ يُقرأ ارتباكا.**
                    header = if (citiesVm.cities.isEmpty() && guest) {
                        null
                    } else {
                        {
                            if (!guest) {
                                InviteDrawerRow {
                                    overlay.show(Overlay.Menu(CustomerItems.INVITE))
                                    scope.launch { drawer.close() }
                                }
                                androidx.compose.foundation.layout.Spacer(Modifier.height(Rahal.space.sm))
                            }
                            if (citiesVm.cities.isNotEmpty()) {
                                CityRow(CityScope.nameOf(citiesVm.cities)) {
                                    cityOpen = true
                                    scope.launch { drawer.close() }
                                }
                            }
                        }
                    },
                )
            }
        },
    ) {
        val over = overlay.current

        // **وورقةُ المدن تُفتح فوق كلّ شيء** — تُبنى هنا لا في الدرج:
        // **الدرجُ يُغلق عند الاختيار، وورقةٌ داخلَه تُغلق معه** قبل أن
        // تُقرأ.
        if (cityOpen) {
            CitySheet(
                cities = citiesVm.cities,
                chosenID = CityScope.chosen?.id,
                onPick = { c ->
                    CityScope.choose(ctx, c)
                    cityOpen = false
                },
                onClose = { cityOpen = false },
            )
        }


        Scaffold(
            topBar = {
              androidx.compose.foundation.layout.Column {
                // **والشريطُ العلويُّ من الوحدة** — الجرسُ والسمةُ
                // والمحفظة. **ولا رقاقةَ تقييمٍ للزبون**: هو لا يُحاسَب
                // على رقمٍ، **ورقاقةٌ لا معنى لها ازدحامٌ لا خبر.**
                TopBar(
                    balance = shell.balance,
                    unread = shell.unread,
                    onMenu = { scope.launch { drawer.open() } },
                    // **وضغطةٌ ثانيةٌ تُغلقها** — (قرارُ المالك
                    // ٢٠٢٦-٠٨-١٣، وكان في السائق وحدَه).
                    onNotifications = {
                        overlay.toggle(Overlay.Inbox)
                        if (overlay.current == Overlay.Inbox) shell.openInbox()
                    },
                    onWallet = { overlay.show(Overlay.Wallet) },
                    // **أيقونةُ «بطاقاتي» بجانب المحفظة** (قرارُ المالك ٢٠٢٦-١١-٢٧) — لا للضيف، ولا إن أُطفئت البطاقتان.
                    onCards = if (!guest && Loyalty.state.anyCardEnabled) {
                        { overlay.show(Overlay.Cards) }
                    } else {
                        null
                    },
                    cardsBadge = Loyalty.state.cardsBadge(),
                    guest = guest,
                    // **ولا عنوانَ لضيف** — (قرارُ المالك ٢٠٢٦-٠٨-١٤:
                    // «لا يمكن أن يرى كلَّ المعلومات وهو لم يسجّل
                    // دخولاً بعد»). **ومن لا حسابَ له لا عناوينَ له**،
                    // وزرٌّ يفتح قائمةً فارغةً أبداً يُقرأ عطبا.
                    // ══════════════════════════════════════════════
                    // **ولا يُعرض إلّا حيث يُطلب**
                    // ══════════════════════════════════════════════
                    //
                    // (طلبُ المالك ٢٠٢٦-٠٨-١٨: «زرُّ التوصيل إلى يظهر
                    //  فقط في قسم تسوّق وطلب خاصّ، باقي الأقسام لا
                    //  ضرورةَ أن يكون ظاهراً أصلاً».)
                    //
                    // **والعنوانُ يخصّ ما سيُطلب** — **ومن يقرأ طلباتِه
                    // أو يعدّل حسابَه لا يسأل «إلى أين أُوصّل».**
                    //
                    // **وعنصرٌ يُعرض حيث لا يُستعمل يُضعف معناه حيث
                    // يُستعمل** — تعتاد العينُ تخطّيه.
                    onAddress = if (guest || (tab != Tab.Shop && tab != Tab.Custom)) {
                        null
                    } else {
                        { DeliveryAddress.open() }
                    },
                    // ══════════════════════════════════════════════
                    // **واسمُ العنوان لا سطرُه**
                    // ══════════════════════════════════════════════
                    //
                    // (طلبُ المالك ٢٠٢٦-٠٨-١٨: «بدل كتابة العنوان
                    //  المفروض نكتب البيت أو العمل حسب اسم العنوان،
                    //  هيك يصير احترافيّاً أكثر».)
                    //
                    // **وسطرٌ فيه منطقةٌ وشارعٌ وطابقٌ يُقصّ بنقاطٍ في
                    // شريطٍ ضيّق** — فيُقرأ نصفُه ولا يُعرف أيُّ عنوانٍ
                    // هو. **والاسمُ يُقرأ بنظرة.**
                    addressLabel = accountVm.state.addresses
                        .let { selectedAddress(it) }
                        ?.let { stringResource(addressKindLabel(it.kind)) }
                        .orEmpty(),
                )
                // **«في نسخة جديدة — حدّث»** (قرارُ المالك ٢٠٢٦-١٠-٢١) — من حيث ثُبِّت.
                com.rahalgo.customer.update.UpdateStrip()
              }
            },
            bottomBar = {
                // ══════════════════════════════════════════════════════
                // **وحسابي في يسار الشريط السفليّ**
                // ══════════════════════════════════════════════════════
                //
                // (قرارُ المالك ٢٠٢٦-٠٨-١٤: «ومن الأسفل حسابي على
                //  يسار».)
                //
                // **وآخرُ البنود هو الأيسر** — الشاشةُ من اليمين إلى
                // اليسار، **ومن رتّبها بعينه رتّبها معكوسةً في
                // العربيّة.**
                //
                // **وقاعدةٌ تفصل الشريطين**: الأعلى أخبارٌ تُقرأ
                // بنظرةٍ — رصيدٌ وجرس. **والأسفلُ أماكنُ يُنتقل إليها.**
                Box(contentAlignment = Alignment.TopCenter) {
                com.rahalgo.ui.RahalNavigationBar(height = 62.dp) {
                    // ══════════════════════════════════════════════════════
                    // **«تسوق» بالنص أكبرَ من الباقي، واثنان يميناً واثنان يساراً** (قرارُ المالك
                    // ٢٠٢٦-١١-١٣) — يميناً «سلتي» و«طلباتي»، ويساراً «طلب خاص» و«حسابي».
                    // ══════════════════════════════════════════════════════
                    //
                    // **وأوّلُ البنود أيمنُها** — الشاشةُ من اليمين إلى اليسار. **والسلّةُ تُنزل رايتَها
                    // بكلّ تبويب** (`overlay.clear()`، شكوى ٢٠٢٦-٠٨-١٨). **والزائرُ لا سلّةَ له ولا طلبات**
                    // (٢٠٢٦-١٠-١٦) — فيبقى له «تسوق» و«حسابي» كما كان.
                    if (!guest) {
                        Tab(
                            selected = tab == Tab.Cart && over == Overlay.None,
                            onClick = { tab = Tab.Cart; overlay.clear() },
                            icon = com.rahalgo.ui.R.drawable.ic_cart,
                            label = R.string.cart_title,
                            badge = com.rahalgo.customer.cart.Cart.count,
                            badgeColor = Rahal.colors.accent,
                        )
                        Tab(
                            selected = tab == Tab.Orders && over == Overlay.None,
                            onClick = { tab = Tab.Orders; overlay.clear() },
                            icon = R.drawable.ic_orders,
                            label = R.string.nav_orders_mine,
                        )
                        // **«تسوق» اسمُه على سطر الباقي، وشعارُه نافرٌ فوقه** (قرارُ المالك ٢٠٢٦-١١-١٣).
                        RahalNavLabelOnly(
                            selected = tab == Tab.Shop && over == Overlay.None,
                            onClick = { tab = Tab.Shop; overlay.clear() },
                            label = R.string.nav_shop,
                            modifier = Modifier.testTag("nav_shop"),
                        )
                        Tab(
                            selected = tab == Tab.Custom && over == Overlay.None,
                            onClick = { tab = Tab.Custom; overlay.clear() },
                            icon = R.drawable.ic_custom,
                            label = R.string.nav_custom_order,
                        )
                    } else {
                        Tab(
                            selected = tab == Tab.Shop && over == Overlay.None,
                            onClick = { tab = Tab.Shop; overlay.clear() },
                            icon = R.drawable.ic_store,
                            label = R.string.nav_shop,
                        )
                    }
                    // **وحسابي آخرا فهو في اليسار** (٢٠٢٦-٠٨-١٤) — أيقونةُ شخصٍ موحَّدة (٢٠٢٦-٠٨-٢٣)،
                    // **وللزائر بابُ الدخول أو إنشاء الحساب** (٢٠٢٦-١٠-١٦).
                    Tab(
                        selected = tab == Tab.Account && over == Overlay.None,
                        onClick = { tab = Tab.Account; overlay.clear() },
                        icon = com.rahalgo.ui.R.drawable.ic_user,
                        label = R.string.nav_profile,
                    )
                }
                // **الشعارُ النافر** — فوق بند الوسط، نصفُه فوق الشريط. **وللزائر لا وسط** (بندان فقط).
                if (!guest) {
                    com.rahalgo.ui.RahalNavRaisedLogo(
                        selected = tab == Tab.Shop && over == Overlay.None,
                        onClick = { tab = Tab.Shop; overlay.clear() },
                        logo = com.rahalgo.ui.R.drawable.rahal_mark_color,
                        modifier = Modifier.offset(y = (-14).dp),
                    )
                }
                }
            },
        ) { padding ->
            // **حشوةٌ مركزيّةٌ لقرص الحديث** — كلُّ شاشةٍ قابلةٍ للتمرير تقرؤها (`LocalChatFabInset`)
            // فيرتفع آخرُ محتواها فوق القرص، **وتصفَّر حين يختفي القرص.**
            androidx.compose.runtime.CompositionLocalProvider(
                com.rahalgo.ui.LocalChatFabInset provides
                    (if (!guest && liveChat.chats.isNotEmpty()) com.rahalgo.ui.ChatFabInset else 0.dp),
            ) {
            Box(
                Modifier
                    .fillMaxSize()
                    .padding(
                        top = padding.calculateTopPadding(),
                        bottom = padding.calculateBottomPadding(),
                    ),
                contentAlignment = Alignment.Center,
            ) {
                if (over != Overlay.None) BackHandler { overlay.clear() }

                // ══════════════════════════════════════════════════════
                // **قرصُ الحديث — فوق كلّ شاشةٍ لا في شاشةِ الطلبات**
                // ══════════════════════════════════════════════════════
                //
                // (قرارُ المالك ٢٠٢٦-٠٨-١٩: «زرُّ الدردشة يجب أن يكون
                //  عائماً فوق كلّ الصفحات… مو معقول إلّا يفوت على
                //  الطلبات مشان يشوف الدردشة».)
                //
                // **ورُكّب أوّلاً في شاشة الطلبات فكان عيبَه نفسَه**:
                // من ينتظر ردَّ سائقه يتصفّح السوقَ أو يقرأ حسابَه،
                // **والقرصُ الذي يظهر حيث لا تحتاجه لا يُغني.**
                //
                // **وهنا يُركَّب مرّةً** — كالرسالة الطافية وشريط
                // الشبكة والافتتاح: **وثلاثةُ تركيباتٍ تُنسى في واحد.**
                when {
                    // ══════════════════════════════════════════════════
                    // **وما يخصّه يطلب حساباً — قبل النداء لا بعده**
                    // ══════════════════════════════════════════════════
                    //
                    // **وبابٌ يُفتح لضيفٍ ثمّ يردّه المحرّكُ بـ٤٠١**
                    // يُقرأ عطباً في التطبيق: **الشاشةُ تدور ثمّ تقول
                    // «الجلسة منتهية» لمن لم يدخل قطّ.**
                    //
                    // **والسوقُ وصفحاتُ المنصّة ليست منه** — عامّةٌ في
                    // المحرّك، **فتُفتح كما تُفتح في الويب.**
                    guest && tab == Tab.Account && over == Overlay.None && authPane != null ->
                        authPane()

                    guest && needsAccount(tab, over) ->
                        NeedAccount(askLogin)

                    over is Overlay.Menu && PlatformPages.has(over.key) ->
                        // **وتعليماتُ الزبون لا تعليماتُ السائق** —
                        // سلّةٌ وعنوانٌ مقابلَ ورديّةٍ وصندوق.
                        // **وسهمُ رجوعٍ فوقها** (قرارُ المالك ٢٠٢٦-١٠-٣٠).
                        PlatformScreen(
                            vm = pagesVm,
                            key = over.key,
                            role = HelpRole.Customer,
                            onBack = { overlay.clear() },
                        )

                    // **وسجلُّ الطلبات يقرأ نموذجَ الطلبات نفسَه** —
                    // بابٌ واحدٌ بشرطٍ مختلف، **ونموذجان يعنيان نسختين
                    // من ترجمة الحال ومن حسبة المهلة.**
                    over is Overlay.Menu && over.key == CustomerItems.HISTORY ->
                        OverlayPage(menuTitle(over.key), onBack = { overlay.clear() }) {
                            HistoryScreen(ordersVm, onOpenCart = { overlay.clear(); tab = Tab.Cart })
                        }

                    over is Overlay.Menu && over.key == CustomerItems.PRIZES ->
                        OverlayPage(menuTitle(over.key), onBack = { overlay.clear() }) {
                            PrizesScreen(prizesVm)
                        }

                    over is Overlay.Menu && over.key == CustomerItems.CHATS -> {
                        androidx.compose.runtime.LaunchedEffect(Unit) { chatsVm.load() }
                        OverlayPage(menuTitle(over.key), onBack = { overlay.clear() }) {
                            ChatsScreen(
                                chatsVm,
                                titled = false,
                                // **ومن قرأ حديثاً من «دردشاتي» يسقط عدُّه من القرص أيضاً** — كالقرص العائم نفسِه
                                // (انظر `OrderChatSheet`)، وإلّا بقيت شارتُه على الرقم القديم حتّى نبضةٍ أخرى.
                                onOpened = liveChat::markRead,
                                onLoaded = { liveChat.load() },
                            )
                        }
                    }

                    // **وخيطُ الشكوى المفتوح له رأسُه وسهمُه** — فلا رأسان فوق بعض.
                    over is Overlay.Menu && over.key == CustomerItems.TICKETS && mineVm.openTicketId != null ->
                        MineScreen(mineVm, over.key)

                    over is Overlay.Menu -> OverlayPage(menuTitle(over.key), onBack = { overlay.clear() }) {
                        MineScreen(
                            mineVm, over.key,
                            address = selectedAddress(accountVm.state.addresses),
                            // **واسمُ المتجر يعيده إلى السوق على صفحة المتجر** (٢٠٢٦-١٠-١٨).
                            onOpenStore = { id ->
                                overlay.clear()
                                tab = Tab.Shop
                                shopVm.openStore(id)
                            },
                            onBrowse = { overlay.clear(); tab = Tab.Shop },
                        )
                    }

                    // ══════════════════════════════════════════════
                    // **والمحفظةُ شاشةُ السائق نفسُها — بلا سحب**
                    // ══════════════════════════════════════════════
                    //
                    // (قرارُ المالك ٢٠٢٦-٠٨-١٤: «ابنِ المحفظة بشكلٍ
                    //  صحيحٍ وكامل».)
                    //
                    // **والزبونُ لا يسحب** — رصيدُه يُنفَق لا يُقبَض،
                    // **وزرُّ سحبٍ لمن لا يستطيع يُملأ نموذجُه ثمّ
                    // يُردّ.**
                    //
                    // **وما سواه واحد**: الرصيدُ والحركاتُ بأسمائها
                    // والكشفُ المطبوع.
                    over == Overlay.Wallet -> WalletScreen(
                        vm = walletVm,
                        payouts = false,
                        topUpInfo = true,
                        // **وسهمُ رجوعٍ فوقها** (قرارُ المالك ٢٠٢٦-١٠-٣٠).
                        onBack = { overlay.clear() },
                    )

                    // **«بطاقاتي»** (٢٠٢٦-١١-٢٧) — بطاقتا رحّال غو واليوم كبيرتين، وسهمُ رجوعٍ كالمحفظة.
                    over == Overlay.Cards -> {
                        val cardsScope = androidx.compose.runtime.rememberCoroutineScope()
                        LaunchedEffect(Unit) { Loyalty.refresh(cardsScope) }
                        com.rahalgo.ui.LoyaltyCardsScreen(
                            card = Loyalty.state,
                            seenKey = "customer",
                            onBack = { overlay.clear() },
                        )
                    }

                    // **والصندوقُ يُقرأ ثمّ يُغلق** — وفارغٌ حتّى يصل،
                    // **فلا تُعرض قائمةٌ فارغةٌ على أنّها «لا
                    // إشعارات».**
                    over == Overlay.Inbox -> InboxSheet(
                        items = shell.inbox.orEmpty(),
                        onMarkAll = shell::markAllRead,
                        onOpen = shell::markOneRead,
                    )

                    // ══════════════════════════════════════════════
                    // **وحسابي شاشةُ السائق نفسُها**
                    // ══════════════════════════════════════════════
                    //
                    // (قرارُ المالك ٢٠٢٦-٠٨-١٤: «الآن صفحة حسابي».)
                    //
                    // **الاسمُ والصورةُ وواتساب والرقمُ وكلمةُ المرور
                    // والعناوينُ وحذفُ الحساب** — كلُّها واحدةٌ عند
                    // الدورين، **ولا بندَ فيها يخصّ سائقا.**
                    // **والسوقُ يُتصفَّح بلا حساب** — من فتح التطبيقَ
                    // جاء يرى بضاعة.
                    // **والسلّةُ تغطّي السوق** — ومن أرسل طلبَه
                    // انتقل إلى «طلباتي» ليتابعه: **شاشةُ نجاحٍ تُغلق
                    // ثمّ يُسأل «وأين طلبي؟».**
                    // ══════════════════════════════════════════════════
                    // **وما قبل الافتتاح حالٌ مقصودةٌ لا خطأ** (`PL`)
                    // ══════════════════════════════════════════════════
                    //
                    // **وكان التطبيقُ يرسم سوقاً ثمّ يبدّله رسالةَ
                    // خطأٍ حين يردّ المحرّكُ ٥٠٣** — **وحالٌ مقصودةٌ
                    // تُقرأ خطأً تُرى عطباً.**
                    //
                    // **والحسابُ يبقى مفتوحاً**: **من له حسابٌ يدخل
                    // ويرى حسابَه** — **وإغلاقُ السوق ليس إغلاقَ
                    // الباب.**
                    //
                    // **ولا يُقاس هنا شيء**: `Serving` **تقرأ ما قاله
                    // الخادم**، **والمنعُ في `launch_gate` على كلّ
                    // حال.**
                    Serving.preLaunch && tab != Tab.Account ->
                        PreLaunch(guest = guest, onAskLogin = askLogin)

                    tab == Tab.Cart -> CartScreen(
                        cartVm,
                        address = selectedAddress(accountVm.state.addresses),
                        // **رصيدُ المحفظة الموثوق** (`CUST-WAL-011..014`) — من
                        // `ShellViewModel`؛ تحديثُه يُعيد تقييمَ أهليّة المحفظة.
                        walletBalance = shell.balance,
                        onDone = {
                            tab = Tab.Orders
                            ordersVm.load()
                        },
                        onBrowse = { tab = Tab.Shop },
                    )

                    tab == Tab.Shop -> Box(Modifier.fillMaxSize()) {
                        ShopScreen(
                            vm = shopVm,
                            // **والإعجابُ يحتاج حساباً** — والضيفُ يُساق
                            // إلى الدخول لا يُردّ بصمت: **قلبٌ يُضغط فلا
                            // يقع شيءٌ يُقرأ عطبا.**
                            onLike = { item ->
                                if (guest) askLogin() else mineVm.toggleFavorite(item.id)
                            },
                            liked = mineVm.liked,
                            // **وعنوانُ التوصيل تُقرأ عليه الإتاحة** —
                            // **قبل أن يُملأ شيء** (`PC`).
                            address = selectedAddress(accountVm.state.addresses),
                            // **ومن لا عنوانَ له يُسأل** — **ولا يُخترَع
                            // له عنوان** (`PC-02`).
                            onNeedAddress = {
                                if (guest) askLogin() else DeliveryAddress.open()
                            },
                            // **المدنُ الفعّالة** (Batch 3c) — لاستعراضِ سوقِ المدينةِ الرائدة.
                            cities = citiesVm.cities,
                            // **زرُّ الهديّة** — والضيفُ يُساق إلى الدخول كباقي ما يخصّ الحساب.
                                onOpenPrizes = {
                                if (guest) askLogin() else overlay.show(Overlay.Menu(CustomerItems.PRIZES))
                            },
                        )
                        // **هديّةٌ عائمةٌ ثلاثيّةُ الأبعاد** (ملاحظةُ المالك ٢٠٢٦-١١-٢٤: «ايقونة الهدية
                        // لازم عائمة ثري دي واضحة») — زاويةُ السوق السفلى، فوق البضاعة.
                        com.rahalgo.customer.prizes.FloatingGift(
                            badge = if (guest) null else prizesVm.badge,
                            onClick = {
                                if (guest) askLogin() else overlay.show(Overlay.Menu(CustomerItems.PRIZES))
                            },
                            modifier = Modifier
                                .align(Alignment.BottomEnd)
                                .padding(Rahal.space.md),
                        )
                    }

                    // ══════════════════════════════════════════════
                    // **ولوحةُ العنوان تغطّي ما تحتها**
                    // ══════════════════════════════════════════════
                    //
                    // **وقبل التبويبات في الترتيب** — ولو جاءت بعدها
                    // لَغطّاها التبويبُ فلا تُرى أبدا.
                    tab == Tab.Orders -> OrdersScreen(
                        ordersVm,
                        walletBalance = shell.balance,
                        onBrowse = { tab = Tab.Shop },
                        onOpenCart = { tab = Tab.Cart },
                    )

                    // **ونجاحُ الطلب الخاصّ ينقله إلى «طلباتي»** —
                    // (شكوى المالك ٢٠٢٦-٠٨-١٨): **نموذجٌ يبقى مملوءاً
                    // بعد الإرسال يُقرأ «لم يُرسَل»**، فيُضغط ثانيةً
                    // وثالثةً فيخرج ثلاثةُ سائقين إلى بابٍ واحد.
                    tab == Tab.Custom -> CustomScreen(
                        customVm,
                        // **والعنوانُ من حسابه** — (طلبُ المالك
                        // ٢٠٢٦-٠٨-١٨)، **وبابُ الاختيار هو بابُ الشريط
                        // نفسُه**: لوحةٌ واحدةٌ لا اثنتان تفترقان.
                        address = selectedAddress(accountVm.state.addresses),
                        onOpenAddresses = { DeliveryAddress.open() },
                        onSent = { tab = Tab.Orders },
                    )

                    tab == Tab.Account -> AccountScreen(
                        vm = accountVm,
                        settings = { com.rahalgo.customer.live.LiveAutoSetting() },
                        onLoggedOut = onLogout,
                        // **والزبونُ ليس عاملا** — لا دوامَ له، **وسببُ
                        // توثيقِ واتساب عنده أن يُحفظ حسابُه وتصله
                        // أخبارُ طلبه.**
                        worker = false,
                        // **ولا إشعاراتِ بعد** — نقطةُ Firebase تُضاف
                        // في خطوتها، **وقسمُ فحصٍ لميزةٍ لم تُبنَ يُقرأ
                        // عطبا.**
                        push = false,
                        picker = mapPicker,
                        profileHeader = true,
                        // **وزرُّ «حسابي» يفتح الصفحةَ نفسَها** — (طلبُ
                        // المالك ٢٠٢٦-٠٨-١٨: «يفتح نفس الموقع بنفس
                        // الطريقة، والتعديل أيضا»).
                        onEditAddress = { a -> DeliveryAddress.edit(a?.id) },
                    )

                    // **ولا حالَ رابعة** — التبويباتُ أربعةٌ كلُّها
                    // مبنيّة، **وفرعٌ يبقى «ينتظر بناءه» بعد أن بُني
                    // يُخفي عطباً في التوجيه.**
                    else -> Unit
                }

                // ══════════════════════════════════════════════════════
                // **ورأيُه يُطلب حين يصل طلبُه — لا حين يبحث عن الزرّ**
                // ══════════════════════════════════════════════════════
                //
                // (قرارُ المالك ٢٠٢٦-٠٨-١٥: «لا يظهر التقييمُ بشكلٍ
                //  تلقائيّ بعد استلام الطلب، وهيك المفروض».)
                //
                // **وموضعُها الغلافُ لا شاشةُ الطلبات**: من كان في
                // السوق حين وصل طلبُه **يُسأل وهو فيه** — ومن لا يفتح
                // «طلباتي» لا يُسأل أبدا.
                //
                // **ولا تُعرض لضيف** — ولا وهو في السلّة يدفع.
                // ══════════════════════════════════════════════════════
                // **وسعرٌ ينتظر تأكيدَه يُسأل عنه من أيّ شاشة** (قرارُ المالك ٢٠٢٦-١٠-١٥)
                // ══════════════════════════════════════════════════════
                //
                // **والتسليمُ موقوفٌ على جوابه** — فلا ينتظر أن يفتح «طلباتي».
                // **ويسبق سؤالَ التقييم**: نافذتان معاً تتراكبان، **والسعرُ أعجل.**
                val pendingQuote = if (!guest) ordersVm.pendingQuote else null
                pendingQuote?.let { o ->
                    com.rahalgo.customer.orders.QuoteConfirmDialog(
                        order = o,
                        walletBalance = shell.balance,
                        confirming = ordersVm.acting,
                        onConfirmQuote = { method, tip -> ordersVm.confirmQuote(o, method, tip) },
                        onRejectQuote = { ordersVm.rejectQuote(o.id) },
                        onDismiss = { ordersVm.dismissQuote(o) },
                    )
                }
                // ══════════════════════════════════════════════════════
                // **«شارك موقعك المباشر» حين يصير طلبُه بالطريق** (قرارُ المالك ٢٠٢٦-١٠-١٦)
                // ══════════════════════════════════════════════════════
                //
                // **مرّةً واحدةً لكلّ طلب ومن أيّ شاشة** — والسعرُ قبله: نافذتان لا تتراكبان.
                // **وبلا إذنٍ يُطلب الإذن** — فإن رُفض قيل له لماذا لم تبدأ المشاركة.
                val liveCtx = androidx.compose.ui.platform.LocalContext.current
                var liveAsking by remember { mutableStateOf<String?>(null) }
                // **والموقعُ المطفأُ يُشغَّل قبل المشاركة** (قرارُ المالك ٢٠٢٦-١٠-٢١) — نافذةُ
                // غوغل «موافق» من داخل التطبيق، **ثمّ تبدأ وحدَها.** وإن رفض قيل له لماذا.
                var liveEnabling by remember { mutableStateOf<String?>(null) }
                val enableForLive = com.rahalgo.map.rememberLocationEnabler { on ->
                    val id = liveEnabling
                    liveEnabling = null
                    if (id != null && on) {
                        com.rahalgo.customer.live.LiveShare.start(liveCtx, id)
                    } else if (id != null) {
                        com.rahalgo.ui.Flash.fail(liveCtx.getString(R.string.live_needs_location_on))
                    }
                }
                val startLive: (String) -> Unit = { id ->
                    if (com.rahalgo.ui.locationServiceEnabled(liveCtx)) {
                        com.rahalgo.customer.live.LiveShare.start(liveCtx, id)
                    } else {
                        liveEnabling = id
                        enableForLive()
                    }
                }
                val askLive = rememberLauncherForActivityResult(
                    ActivityResultContracts.RequestMultiplePermissions(),
                ) { _ ->
                    val id = liveAsking
                    liveAsking = null
                    if (id != null && com.rahalgo.map.Here.granted(liveCtx)) {
                        startLive(id)
                    } else if (id != null) {
                        com.rahalgo.ui.Flash.fail(liveCtx.getString(R.string.live_denied))
                    }
                }
                val pendingLive = if (!guest && pendingQuote == null) ordersVm.pendingLiveShare else null
                // **«موقعك الصح هون؟»** (قرارُ المالك ٢٠٢٦-١٠-٢١) — بعد السعر والمشاركة، لا فوقهما.
                // **ونافذةٌ واحدةٌ لا اثنتان في الفتحة** (البند ١٣) — انظر `LaunchPopups`.
                val pendingFix = if (!guest && pendingQuote == null && pendingLive == null) {
                    ordersVm.pendingDropoffFix?.takeIf { LaunchPopups.claim("fix") }
                } else {
                    null
                }
                pendingFix?.let { o ->
                    com.rahalgo.ui.ConfirmDialog(
                        title = stringResource(R.string.dropoff_fix_title),
                        body = stringResource(R.string.dropoff_fix_body),
                        confirm = stringResource(R.string.dropoff_fix_yes),
                        onConfirm = { ordersVm.answerDropoffFix(o, accept = true) },
                        onDismiss = { ordersVm.answerDropoffFix(o, accept = false) },
                        danger = false,
                    )
                }
                // **والمشاركةُ التلقائيّة** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — ما دام تفضيلُ «شارك موقعي
                // المباشر» مفعّلاً والإذنُ والموقعُ جاهزَين تبدأ بلا سؤال، **والإيقافُ في بطاقة
                // الطلب والإشعار.** وبلا إذنٍ تُسأل النافذةُ كما كانت.
                //
                // **وتبدأ لحظةَ التأكيد وتعود كلّما فُتح التطبيق** (قرارُ المالك ٢٠٢٦-١١-٢٣: «اذا
                // فاتح او مسكر يظل الموقع المباشر شغال») — **ما لم يوقفها بيده لهذا الطلب.**
                // ══════════════════════════════════════════════════════
                // **الطرفُ الآخر: «نعم» تبدأ المشاركةَ بلا زرٍّ ثانٍ** (قرارُ المالك ٢٠٢٦-١١-٢٨)
                // ══════════════════════════════════════════════════════
                //
                // **إذنٌ أماميٌّ فقط** (لا خلفيّ) — يُطلب بعد «نعم» مباشرةً إن لم يكن ممنوحاً؛ ومن رفض أو أُطفئ
                // موقعُه أُرسل عنوانُه المحفوظ الافتراضيّ مرّةً واحدة.
                var partyAsking by remember { mutableStateOf<com.rahalgo.shared.customer.PartyView?>(null) }
                val startParty: (com.rahalgo.shared.customer.PartyView) -> Unit = { v ->
                    if (com.rahalgo.map.Here.granted(liveCtx) && com.rahalgo.ui.locationServiceEnabled(liveCtx)) {
                        com.rahalgo.customer.live.LiveShare.startParty(
                            liveCtx, v.orderId, com.rahalgo.customer.live.PartyPolicy.isAmanah(v.kind),
                        )
                    } else {
                        com.rahalgo.customer.live.Party.sendSavedAddress(scope, v.orderId)
                    }
                }
                val askParty = rememberLauncherForActivityResult(
                    ActivityResultContracts.RequestMultiplePermissions(),
                ) { _ ->
                    val v = partyAsking
                    partyAsking = null
                    if (v != null) startParty(v)
                }
                val beginParty: (com.rahalgo.shared.customer.PartyView) -> Unit = { v ->
                    if (com.rahalgo.map.Here.granted(liveCtx)) {
                        startParty(v)
                    } else {
                        partyAsking = v
                        askParty.launch(
                            arrayOf(
                                android.Manifest.permission.ACCESS_FINE_LOCATION,
                                android.Manifest.permission.ACCESS_COARSE_LOCATION,
                            ),
                        )
                    }
                }
                if (!guest) {
                    com.rahalgo.customer.live.PartyPolicy.promptTarget(
                        com.rahalgo.customer.live.Party.orders, com.rahalgo.customer.live.Party.promptId,
                    )?.let { v ->
                        com.rahalgo.customer.live.PartyDialog(
                            view = v,
                            busy = com.rahalgo.customer.live.Party.busy,
                            onYes = { payFee ->
                                com.rahalgo.customer.live.Party.answer(
                                    liveCtx, scope, v, yes = true, onYes = beginParty, payFee = payFee,
                                )
                            },
                            onNo = {
                                com.rahalgo.customer.live.Party.answer(liveCtx, scope, v, yes = false, onYes = {})
                            },
                            onDismiss = com.rahalgo.customer.live.Party::dismiss,
                        )
                    }
                    // **ومن قال «نعم» تُستأنف مشاركتُه كلّما فُتح التطبيق** — بلا لمسةٍ، وبإذنٍ ممنوحٍ فقط.
                    val resume = com.rahalgo.customer.live.PartyPolicy.resumeTarget(
                        com.rahalgo.customer.live.Party.orders,
                        com.rahalgo.customer.live.LiveStopped.load(liveCtx),
                        com.rahalgo.customer.live.LiveShare.activePartyId,
                        com.rahalgo.map.Here.granted(liveCtx) && com.rahalgo.ui.locationServiceEnabled(liveCtx),
                    )
                    if (resume != null) {
                        LaunchedEffect(resume.orderId) {
                            com.rahalgo.customer.live.LiveShare.startParty(
                                liveCtx, resume.orderId, com.rahalgo.customer.live.PartyPolicy.isAmanah(resume.kind),
                            )
                        }
                    }
                }
                val liveReady = !guest &&
                    com.rahalgo.customer.live.LiveAuto.load(liveCtx) &&
                    com.rahalgo.map.Here.granted(liveCtx) &&
                    com.rahalgo.ui.locationServiceEnabled(liveCtx)
                val autoOrder = if (liveReady) {
                    com.rahalgo.customer.live.LiveSharePolicy.autoStart(
                        ordersVm.open,
                        com.rahalgo.customer.live.LiveStopped.load(liveCtx),
                        // **ومشاركةُ الطرف الآخر القائمةُ لا يحلّ محلَّها تشغيلٌ تلقائيٌّ لطلبي.**
                        com.rahalgo.customer.live.LiveShare.activeOrderId
                            ?: com.rahalgo.customer.live.LiveShare.activePartyId,
                    )
                } else {
                    null
                }
                if (autoOrder != null) {
                    LaunchedEffect(autoOrder.id, autoOrder.status) {
                        ordersVm.decideLiveShare(autoOrder)
                        com.rahalgo.customer.live.LiveShare.start(liveCtx, autoOrder.id)
                    }
                }
                val autoLive = pendingLive != null && liveReady
                if (autoLive && autoOrder == null) {
                    val o = pendingLive!!
                    LaunchedEffect(o.id, o.liveRequestedAt) { ordersVm.decideLiveShare(o) }
                }
                // **ولا نافذةَ «شارك موقعي»** (قرارُ المالك ٢٠٢٦-١١-٢٤: «نافذة شارك موقعي معد تلزمنا»)
                // — **يُطلب إذنُ الموقع من النظام مباشرةً** مرّةً لكلّ طلب، أو يُشغَّل الموقعُ المطفأ،
                // ثمّ تبدأ المشاركة. **ومن أطفأ «شارك موقعي» في الإعدادات لا يُسأل.**
                pendingLive?.takeIf { !autoLive && com.rahalgo.customer.live.LiveAuto.load(liveCtx) }?.let { o ->
                    LaunchedEffect(o.id, o.liveRequestedAt) {
                        ordersVm.decideLiveShare(o)
                        if (com.rahalgo.map.Here.granted(liveCtx)) {
                            startLive(o.id)
                        } else {
                            liveAsking = o.id
                            askLive.launch(
                                arrayOf(
                                    android.Manifest.permission.ACCESS_FINE_LOCATION,
                                    android.Manifest.permission.ACCESS_COARSE_LOCATION,
                                ),
                            )
                        }
                    }
                }
                if (!guest && tab != Tab.Cart && pendingQuote == null && pendingLive == null) {
                    // **السؤالُ التلقائيُّ مرّةً واحدة** — يُثبَّت فلا يعود عند
                    // الإقلاعِ/العودةِ/النبضةِ/إعادةِ الوصل. **واليدويُّ في بطاقة
                    // الطلب** (`OrdersScreen.onRate`) لمن أراد بعد الإغلاق.
                    ordersVm.askRate?.takeIf { LaunchPopups.claim("rate") }?.let { o ->
                        // **وصله طلبٌ** — فتعود بطاقةُ «عجبتك الخدمة؟ ادعُ صديقاً» مرّةً (٢٠٢٦-١٠-٣٠).
                        LaunchedEffect(Unit) { InviteNudge.markDelivered(context) }
                        RateDialog(
                            orderLabel = com.rahalgo.customer.orders.rateOrderLabel(o),
                            hasDriver = !o.driverName.isNullOrEmpty(),
                            sending = ordersVm.acting,
                            error = ordersVm.actionError,
                            onConfirm = { stars, driverStars ->
                                ordersVm.rate(o.id, stars, driverStars)
                            },
                            onDismiss = ordersVm::dismissRate,
                        )
                    }
                }
                // **ويُرسَم بعد المحتوى** — وفي الصندوق يعلو الأخير.
                if (!guest) {
                    val ctx = androidx.compose.ui.platform.LocalContext.current
                    // **ويُقرأ عند الدخول وعند كلّ إنعاش** — ولا ينتظر
                    // زيارةَ شاشةٍ ليعرف أنّ للزبون سائقاً.
                    androidx.compose.runtime.LaunchedEffect(Unit) {
                        com.rahalgo.ui.Refresh.tick.collect { liveChat.load(ctx) }
                    }
                    // ══════════════════════════════════════════════════
                    // **ووجهةُ الإشعار تفتح حديثَ طلبِها بعينه**
                    // ══════════════════════════════════════════════════
                    //
                    // **ولا تُؤخَذ إلّا وجهتُه هو** — **ومن أخذ كلَّ ما
                    // ينتظر ابتلع وجهةَ عرضٍ لا يعرف كيف يفتحها**
                    // (`CU-CHAT-13`).
                    // ══════════════════════════════════════════════════
                    // **ومستهلِكٌ واحدٌ لكلّ الوجهات** (`DLINK-08`)
                    // ══════════════════════════════════════════════════
                    //
                    // **ومستهلِكان لنوعين يبتلع أحدُهما وجهةَ الآخر** —
                    // **فتُمحى قبل أن تُفتَح، ولا خطأَ ولا أثر.**
                    //
                    // **وتُؤخَذ مرّةً واحدةً** (`Opened.take`) — **ومن
                    // أدار جهازَه فأُعيد بناءُ الشاشة لا يُساق إليها
                    // ثانيةً** (`DLINK-09`).
                    //
                    // **والباردُ والدافئُ سواء**: **`onCreate` و
                    // `onNewIntent` كلاهما يضع الوجهةَ في `Opened`**،
                    // **وهذا يقرؤها حيثما وُضعت** (`DLINK-10`…`13`).
                    val waiting = com.rahalgo.ui.Opened.pending
                    androidx.compose.runtime.LaunchedEffect(waiting) {
                        when (waiting.type) {
                            com.rahalgo.ui.Engagement.DEST_ORDER_CHAT ->
                                liveChat.openId = com.rahalgo.ui.Opened.take().id

                            com.rahalgo.ui.Engagement.DEST_OFFER -> {
                                // **والعرضُ يُفتَح في بابه القائم** —
                                // **بجلبٍ جديدٍ من الخادم لا من ذاكرةِ
                                // أمس.**
                                val id = com.rahalgo.ui.Opened.take().id
                                overlay.show(Overlay.Menu(CustomerItems.OFFERS))
                                mineVm.openOffer(id)
                            }

                            // ══════════════════════════════════════════
                            // **وخبرُ حالةِ الطلب يفتح «طلباتي»** (`CAF-13`)
                            // ══════════════════════════════════════════
                            //
                            // **وكان يسقط إلى البيت** — فيضغط الزبونُ «طلبك
                            // في الطريق» فيُفتَح السوقُ لا طلبُه. **والوجهةُ
                            // تبويبُ الطلبات** (لا صفحةَ طلبٍ مفردةٍ في هذا
                            // التطبيق): **طلبٌ لا يملكه لا يظهر — احتياطٌ آمن.**
                            com.rahalgo.ui.Engagement.DEST_ORDER -> {
                                com.rahalgo.ui.Opened.take()
                                overlay.clear()
                                tab = Tab.Orders
                            }

                            // **و«انضمّ متجر جديد» يفتح صفحةَ المتجر** (قرارُ المالك
                            // ٢٠٢٦-١٠-٢١) — في السوق، كما يفتحها اسمُ المتجر.
                            com.rahalgo.ui.Engagement.DEST_MERCHANT -> {
                                val id = com.rahalgo.ui.Opened.take().id
                                overlay.clear()
                                tab = Tab.Shop
                                shopVm.openStore(id)
                            }

                            // **و«سلّتك ناطرتك» تفتح السلّة** (قرارُ المالك ٢٠٢٦-١١-٢٥) — السلّةُ
                            // عند الجهاز نفسِه، فلا جلبَ ولا معرّفَ يُستعمل.
                            com.rahalgo.ui.Engagement.DEST_CART -> {
                                com.rahalgo.ui.Opened.take()
                                overlay.clear()
                                tab = Tab.Cart
                            }

                            // **و«لديك أمانة/طلب» تفتح بطاقةَ «نعم/لا» لطلبها** (قرارُ المالك ٢٠٢٦-١١-٢٨).
                            com.rahalgo.ui.Engagement.DEST_PARTY_ORDER ->
                                com.rahalgo.customer.live.Party.open(scope, com.rahalgo.ui.Opened.take().id)

                            else -> Unit
                        }
                    }
                    // **ولا قرصَ فوق شريط السلّة والطلب الخاص** (مراجعةُ المحاكي ٢٠٢٦-١١-٢٥) — كان يغطّي الإجماليَّ وزرَّ الإرسال،
                    // والحديثُ يُفتح من «طلباتي» أو من الإشعار.
                    // **لافتةُ «لديك أمانة بانتظار ردّك»** في البيت (قرارُ المالك ٢٠٢٦-١١-٢٨) — والضغطُ يفتح البطاقة.
                    if (tab == Tab.Shop && over == Overlay.None) {
                        val askV = com.rahalgo.customer.live.PartyPolicy.bannerTarget(com.rahalgo.customer.live.Party.orders)
                        askV?.let { v ->
                            com.rahalgo.customer.live.PartyBanner(
                                view = v,
                                modifier = Modifier.align(Alignment.TopCenter),
                                onClick = { com.rahalgo.customer.live.Party.open(scope, v.orderId) },
                            )
                        }
                        // **«ادفع الأجرة من محفظتي» بعد «نعم»** (قرارُ المالك ٢٠٢٦-١١-٢٩) — لمن لم يختره مع «نعم».
                        if (askV == null) {
                            com.rahalgo.customer.live.PartyPolicy.latePayTarget(com.rahalgo.customer.live.Party.orders)?.let { v ->
                                com.rahalgo.customer.live.PartyPayFeeCard(
                                    view = v,
                                    busy = com.rahalgo.customer.live.Party.busy,
                                    modifier = Modifier.align(Alignment.TopCenter),
                                    onPay = { com.rahalgo.customer.live.Party.payFee(liveCtx, scope, v) },
                                )
                            }
                        }
                    }
                    if (liveChat.chats.isNotEmpty() && !((tab == Tab.Cart || tab == Tab.Custom) && over == Overlay.None)) {
                        // ══════════════════════════════════════════════
                        // **وقرصٌ لا يقول أيَّ طلبٍ يفتح لا يختار عنه**
                        // ══════════════════════════════════════════════
                        //
                        // **وواحدٌ يُفتَح** — **وأكثرُ يُعرَض ليختار**
                        // (`CU-CHAT-03`)، **والشارةُ تقول ما يفتحه
                        // القرصُ لا مجموعَ ما لا يراه** (`CU-CHAT-04`).
                        ChatFab(unread = liveChat.badge) {
                            // **يُفتح الحديثُ فوراً** (قرارُ المالك ٢٠٢٦-١٠-٠٦) — ما فيه رسائلُ جديدةٌ أوّلاً،
                            // **والبقيّةُ مربّعاتٌ فوقه** يُبدَّل بينها بضغطة.
                            liveChat.openId = (liveChat.chats.firstOrNull { it.unread > 0 } ?: liveChat.chats.first()).orderId
                        }
                    }
                    liveChat.openId?.let { id ->
                        val cvm: com.rahalgo.ui.OrderChatViewModel = viewModel()
                        com.rahalgo.ui.OrderChatSheet(
                            vm = cvm,
                            orderId = id,
                            // **ومن الحديث إلى طلبِه** — **ولا يُبحث
                            // عنه في شاشةٍ أخرى** (`CU-CHAT-09`).
                            onOpenOrder = {
                                liveChat.openId = null
                                overlay.clear()
                                tab = Tab.Orders
                            },
                            tabs = liveChat.chats.map { it.orderId to it.number },
                            tabUnread = liveChat.chats.associate { it.orderId to it.unread },
                            onSwitch = { liveChat.openId = it },
                            // ══════════════════════════════════════════
                            // **ومن فتح حديثاً أو بدّل إليه فقد قرأه**
                            // ══════════════════════════════════════════
                            //
                            // **يسقط عدُّه الآن** — شارةُ مربّعه وشارةُ القرص — ولا ينتظر نبضةً:
                            // المحرّكُ يَسِمُ الرسائلَ مقروءةً مع قراءة الحديث لكنّه لا يبعث للزبون شيئاً.
                            // **ثمّ تُقرأ الحقيقةُ كلَّما وصل الحديثُ** — فوصولُه هو وسمُ القراءة في المحرّك،
                            // وما اختلف عن الصفر المحلّيّ تربحه الحقيقة. (بلا سياقٍ: فلا رنّةَ لمن يقرأ الآن.)
                            // **واللوحُ هو من يُنادي** — فكلُّ بابٍ يفتحه يُخبر القرصَ بلا تكرار: «دردشاتي»
                            // (`ChatsScreen`) وبطاقةُ الطلب (`OrdersScreen`) يمرّران الاثنتين نفسَيهما.
                            onOpened = liveChat::markRead,
                            onLoaded = { liveChat.load() },
                        ) { liveChat.openId = null }
                    }
                }
            }
            }
        }
    }
}

/**
 * **تبويباتُ الزبون** — بترتيبها في الشريط: يمينٌ إلى يسار.
 *
 * **والسلّةُ منها منذ ٢٠٢٦-٠٨-١٨** — (قرارُ المالك: «السلّةُ خلّيها
 * أيقونةً بالصفّ التحت، ألغِها من مكانها، لأنّ بعض المنتجات راح تبطّل
 * تبيّن»).
 *
 * **وكانت أيقونةً عائمةً** (قرارُه ٢٠٢٦-٠٨-١٥) — **وطافيةٌ فوق شبكةٍ
 * تغطّي آخرَ صفٍّ منها**، ومن نزل إلى آخر الأصناف لم يرَ ما تحتها.
 */
private enum class Tab { Shop, Cart, Orders, Custom, Account }

/** **اسمُ بند القائمة** — عنوانُ رأس صفحته هو اسمُه في القائمة نفسِها. */
@Composable
private fun menuTitle(key: String): String =
    CUSTOMER_ITEMS.firstOrNull { it.key == key }?.let { stringResource(it.label) }.orEmpty()

/**
 * **صفحةٌ من القائمة برأسٍ واحد — سهمُ رجوعٍ وعنوان** (قرارُ المالك ٢٠٢٦-١٠-٣٠).
 *
 * **كان بعضُها بلا سهم** — يفتحها من القائمة ولا يجد طريقَ رجوعٍ غيرَ زرّ الجوال.
 * **فالرأسُ هنا مرّةً للجميع** (كتطبيق المتجر)، والصفحةُ تحته بلا عنوانٍ ثانٍ.
 */
@Composable
private fun OverlayPage(title: String, onBack: () -> Unit, content: @Composable () -> Unit) {
    Column(Modifier.fillMaxSize()) {
        com.rahalgo.ui.PageHeader(
            title = title,
            onBack = onBack,
            modifier = Modifier.padding(start = Rahal.space.lg, end = Rahal.space.lg, top = Rahal.space.sm),
        )
        Box(
            Modifier
                .fillMaxSize()
                .weight(1f),
        ) { content() }
    }
}

/** **بندٌ برسمٍ واسم** — وثلاثةُ نسخٍ منه في شريطٍ واحدٍ حشوٌ يُنسخ. */
@Composable
private fun RowScope.Tab(
    selected: Boolean,
    onClick: () -> Unit,
    icon: Int,
    label: Int,
    badge: Int = 0,
    badgeColor: androidx.compose.ui.graphics.Color = Rahal.colors.danger,
) {
    // **وسمٌ ثابتٌ للأتمتة** (`SR-QA`) — اسمُ مورد اللافتة (nav_shop…) يظهر
    // `resource-id` عبر adb، فيُقاد التبويبُ آليّاً.
    val tag = LocalContext.current.resources.getResourceEntryName(label)
    // **والبندُ من الشريط المشترك** (`RahalNavTab`): لونُ المختار وخطُّه الغليظ واسمُه في سطرٍ
    // واحدٍ يصغر ولا يُقصّ — موضعٌ واحدٌ لكلّ التطبيقات.
    RahalNavTab(
        selected = selected,
        onClick = onClick,
        icon = icon,
        label = label,
        badge = badge,
        modifier = Modifier.testTag(tag),
        badgeColor = badgeColor,
    )
}



/**
 * **أيلزم هذا الموضعَ حساب؟**
 *
 * **والقاعدةُ من المحرّك لا من الذوق**: ما كان تحت `/my` أو `/me` يلزمه
 * توكن، **وما كان تحت `/public` لا.**
 */
private fun needsAccount(tab: Tab, over: Overlay): Boolean = when {
    // ══════════════════════════════════════════════════════════════════
    // **والسلّةُ تُفتح بلا حساب**
    // ══════════════════════════════════════════════════════════════════
    //
    // (قرارُ المالك ٢٠٢٦-٠٨-١٨: تنزل إلى الشريط السفليّ.)
    //
    // **ومن أضاف أصنافاً ثمّ لم يجد أين يراها يقرأ التطبيقَ معطوبا** —
    // وقد زالت الأيقونةُ العائمةُ التي كانت بابَه إليها.
    //
    // **والتسعيرةُ عامّةٌ في المحرّك** (`/public/quote`) — فيرى مجموعَه
    // وأجرتَه. **والحسابُ يُطلب عند الإرسال وحدَه**، وهناك موضعُه:
    // **يبني سلّتَه ثمّ يسجّل ليرسلها**، لا يُردّ على الباب.
    tab == Tab.Cart -> false
    // **والعروضُ عامّةٌ كالسوق** — `public/offers` بلا توكن، **وحجبُها
    // عن ضيفٍ يحجب أقوى ما يجذبه**: (قِيس ٢٠٢٦-٠٨-١٤).
    over is Overlay.Menu ->
        !PlatformPages.has(over.key) && over.key != CustomerItems.OFFERS
    over == Overlay.Wallet || over == Overlay.Inbox || over == Overlay.Account || over == Overlay.Cards -> true
    else -> tab != Tab.Shop
}

/**
 * **ما يُعرض للضيف حيث يلزم حساب.**
 *
 * **ويقول لماذا** — لا «سجّل الدخول» وحدَها: **من عرف السببَ سجّل، ومن
 * قُرع بابُه بلا سببٍ خرج.**
 */
/**
 * ══════════════════════════════════════════════════════════════════════
 * **شاشةُ ما قبل الافتتاح — حالٌ مقصودةٌ لا عطب** (`PL`، ٢٠٢٦-٠٩-١٦)
 * ══════════════════════════════════════════════════════════════════════
 *
 * # ولمَ شاشةٌ لا رسالةُ خطأ
 *
 * **والمنصّةُ تُنزَّل قبل أن تُفتح** — **ومن فتحها رأى دوّاراً ثمّ
 * رسالةً حمراء**: «هذا لم يُفتح بعد». **وحالٌ مقصودةٌ تُقرأ خطأً تُرى
 * عطباً**، **ومن رآها حذف التطبيقَ ولم يعد.**
 *
 * # ولمَ لا دوّارَ فيها
 *
 * **والدوّارُ يقول «انتظر»** — **ولا شيءَ يُنتظَر.** **فتُرسم من
 * أوّلها كما هي.**
 *
 * # والدخولُ يبقى
 *
 * **ومن له حسابٌ يدخل** — **وإغلاقُ السوق ليس إغلاقَ الباب.**
 * **ولا زرَّ إنشاءِ حسابٍ هنا**: `launch.customer_signup` **مغلقٌ،
 * وزرٌّ يُفتح لبابٍ يردّ المحرّكُ طارقَه عبثٌ.**
 *
 * # والنصُّ من اللوحة لا من الحزمة
 *
 * **والعنوانُ ثابتُ حالٍ** — **والنصُّ يبدّله المالكُ بلا نشرٍ في
 * المتجر.** **وفارغُه يقع على نصّ الحزمة**، فلا تبقى الشاشةُ خرساء.
 */
@Composable
private fun PreLaunch(guest: Boolean, onAskLogin: () -> Unit) {
    val notice = Serving.launchNotice.trim()
    Column(
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
        modifier = Modifier
            .fillMaxSize()
            .padding(Rahal.space.xl),
    ) {
        // **أيقونةُ الوقت في دائرةِ الحالة الموحّدة** — «قريباً» حالٌ مقصودةٌ لا خطأ، فلا أحمر.
        Box(
            Modifier
                .size(Rahal.size.stateCircle)
                .clip(Rahal.shape.pill)
                .background(Rahal.colors.brand.copy(alpha = 0.10f)),
            contentAlignment = Alignment.Center,
        ) {
            Icon(
                painter = painterResource(com.rahalgo.ui.R.drawable.ic_time),
                contentDescription = null,
                tint = Rahal.colors.brand,
                modifier = Modifier.size(Rahal.icon.lg),
            )
        }
        Spacer(Modifier.height(Rahal.space.lg))
        Text(
            text = stringResource(R.string.prelaunch_title),
            color = Rahal.colors.ink,
            style = Rahal.type.screenTitle,
            textAlign = TextAlign.Center,
        )
        Spacer(Modifier.height(Rahal.space.sm))
        Text(
            text = if (notice.isNotEmpty()) notice else stringResource(R.string.prelaunch_body),
            color = Rahal.colors.inkMuted,
            style = Rahal.type.body,
            textAlign = TextAlign.Center,
        )
        // **وبابُ الدخول لمن لم يدخل** — **ولا زرَّ إنشاءٍ معه.**
        if (guest) {
            Spacer(Modifier.height(Rahal.space.xl))
            RahalButton(onClick = onAskLogin) {
                Text(stringResource(R.string.prelaunch_login))
            }
        }
    }
}

@Composable
private fun NeedAccount(onAskLogin: () -> Unit) {
    // **حالةُ الفراغ الموحّدة** (`StateMessage`): أيقونةٌ في دائرةٍ وعنوانٌ وسطرٌ — **ثمّ زرٌّ
    // مملوء**: الدخولُ هو الفعلُ الوحيدُ هنا، فلا يكون زرّاً محدَّداً خافتاً.
    Column(
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
        modifier = Modifier.padding(Rahal.space.xl),
    ) {
        com.rahalgo.ui.StateMessage(
            title = stringResource(R.string.guest_title),
            line = stringResource(R.string.guest_hint),
            icon = com.rahalgo.ui.R.drawable.ic_user,
        )
        RahalButton(onClick = onAskLogin, modifier = Modifier.fillMaxWidth()) {
            Text(stringResource(R.string.guest_enter))
        }
    }
}
