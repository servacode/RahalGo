package com.rahalgo.customer.cart

import com.rahalgo.ui.RahalDivider

import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.border
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.material3.RadioButton
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import android.app.Application
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.FilterChip
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.platform.LocalContext
import com.rahalgo.customer.Here
import com.rahalgo.customer.Serving
import com.rahalgo.customer.R
import com.rahalgo.design.Rahal
import com.rahalgo.shared.customer.CartLine
import com.rahalgo.shared.customer.CustomerApi
import com.rahalgo.shared.customer.NewOrder
import com.rahalgo.shared.model.Item
import com.rahalgo.shared.model.Quote
import com.rahalgo.ui.AppCore
import com.rahalgo.ui.Card
import com.rahalgo.ui.KeyValue
import com.rahalgo.shared.model.Address
import com.rahalgo.shared.customer.PromoPreview
import com.rahalgo.ui.Flash
import com.rahalgo.ui.AddressCard
import com.rahalgo.ui.DeliveryAddress
import com.rahalgo.ui.LastPoint
import com.rahalgo.ui.Note
import com.rahalgo.ui.Screen
import com.rahalgo.ui.ScreenTitle
import com.rahalgo.ui.apiError
import com.rahalgo.ui.money
import com.rahalgo.ui.promoReasonText
import com.rahalgo.ui.RahalButton
import com.rahalgo.ui.RahalTextButton
import kotlinx.coroutines.launch
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.Icon
import androidx.compose.ui.res.painterResource
import com.rahalgo.ui.Tone
import androidx.compose.foundation.layout.Box

/**
 * ══════════════════════════════════════════════════════════════════════
 * **السلّة والدفع — والسعرُ من الخادم**
 * ══════════════════════════════════════════════════════════════════════
 *
 * **وحسبةٌ في الجهاز تفترق عمّا يُقيَّد في الطلب** — فيرى سعراً
 * ويُحاسَب بآخر، **وهي أسرعُ طريقةٍ لكسر الثقة.**
 *
 * **فالمجموعُ يُعرض تقريباً حتّى تصل التسعيرة**، **والتوصيلُ والإجماليُّ
 * لا يُعرضان إلّا منها**: **رقمٌ مخمَّنٌ للتوصيل أسوأُ من لا رقم.**
 */
@Composable
fun CartScreen(
    vm: CartViewModel,
    /**
     * **عنوانُ التوصيل المختار** — الافتراضيُّ في حسابه.
     *
     * (طلبُ المالك ٢٠٢٦-٠٨-١٨: «نغيّر زرَّ العنوان أيضاً بصفحة سلّتي
     *  بنفس الطريقة».)
     */
    address: Address?,
    /**
     * **رصيدُ المحفظة الموثوق** — من `ShellViewModel` (`me.wallet().balance`)
     * (`CUST-WAL-011..014`). **لا حسابٌ محلّيٌّ منفصل**: تحديثُه (شحنٌ/إنعاش)
     * يُعيد تقييمَ أهليّة المحفظة، والمحرّكُ يبقى الحاكمَ الأخير.
     */
    walletBalance: Long = 0L,
    onDone: () -> Unit,
    /** **«تصفّح السوق» من السلّة الفارغة** — ينقل لتبويب التسوّق. */
    onBrowse: () -> Unit = {},
) {
    val here = address?.let { LastPoint.Point(it.lat, it.lng, it.text) }
    val context = androidx.compose.ui.platform.LocalContext.current
    val media = { path: String? -> com.rahalgo.customer.Backend.of(context).media(path) }

    // **والتسعيرةُ تُطلب متى تبدّلت السلّةُ أو النقطة** — لا عند الضغط
    // وحدَه: **من رأى الإجماليَّ لحظةَ الدفع فوجده أكبرَ تردّد.**
    LaunchedEffect(Cart.lines, here) { vm.quote(here?.lat, here?.lng) }
    LaunchedEffect(Cart.lines) { vm.loadSuggestions() }
    // **وحالُ الاستقبال تُجدَّد عند فتح السلّة** — **ومن ملأ سلّتَه
    // قبل الإغلاق بدقيقةٍ وفتحها بعده يجب أن يقرأ الحالَ لا أن يضغط.**
    LaunchedEffect(Unit) { vm.refreshServing() }
    // **إشارةُ اللوحة/عودةُ الوصلة تُصحّحان تسعيرةَ السلّة وإتاحتها** (Batch 3b):
    // تبدّلُ إتاحةِ العنوان (تغطية/محافظة/مدينة/منطقة/دوام) يُعاد سؤالُه فوراً،
    // فلا يُرسَل ضدَّ أهليّةٍ شائخة. (وحالُ المنصّة تُجدَّد إجباريّاً من `MainActivity`.)
    LaunchedEffect(Unit) {
        com.rahalgo.ui.Refresh.tick.collect { vm.quote(here?.lat, here?.lng) }
    }
    // **والعودةُ إلى الواجهة تُعيد التسعيرةَ والإتاحة** (تصحيحُ المالك ٢).
    run {
        val cartOwner = androidx.compose.ui.platform.LocalLifecycleOwner.current
        androidx.compose.runtime.DisposableEffect(cartOwner) {
            val o = androidx.lifecycle.LifecycleEventObserver { _, e ->
                if (e == androidx.lifecycle.Lifecycle.Event.ON_RESUME) vm.quote(here?.lat, here?.lng)
            }
            cartOwner.lifecycle.addObserver(o)
            onDispose { cartOwner.lifecycle.removeObserver(o) }
        }
    }

    if (Cart.lines.isEmpty()) {
        Screen {
            ScreenTitle(stringResource(R.string.cart_title), "")
            // **والفراغُ يقول الخطوةَ التالية بزرّ** (تدقيقُ التصميم ٢٠٢٦-١٠-٢٧).
            com.rahalgo.ui.Empty(
                text = stringResource(R.string.cart_empty),
                actionLabel = stringResource(R.string.act_browse_market),
                onAction = onBrowse,
            )
        }
        return
    }

    // ══════════════════════════════════════════════════════════════════
    // **«إنت هلق بعنوان التوصيل؟» — نعم أو لا** (قرارُ المالك ٢٠٢٦-١١-٢٤)
    // ══════════════════════════════════════════════════════════════════
    //
    // **ممكن يطلب لشخص تاني** — وقتها موقعُه المباشر ما بيدلّ على الباب، فـ«لا» = لا مشاركة لهالطلب
    // والكابتنُ بيمشي عالعنوان المكتوب. **والسؤالُ بكلّ طلب**: اليوم لإلو وبكرا لأمّو.
    var askHere by rememberSaveable { mutableStateOf(false) }
    if (askHere) {
        val send = { elsewhere: Boolean ->
            askHere = false
            address?.let {
                vm.send(
                    it.text, it.lat, it.lng,
                    if (vm.walletScope == "none") "cash" else "wallet", vm.promo.trim(), onDone,
                    elsewhere = elsewhere,
                )
            }
            Unit
        }
        com.rahalgo.ui.RahalDialog(
            onDismissRequest = { askHere = false },
            title = { Text(stringResource(R.string.here_title), fontWeight = FontWeight.Bold) },
            text = { Text(stringResource(R.string.here_body)) },
            confirmButton = {
                com.rahalgo.ui.DialogConfirmButton(onClick = { send(false) }) {
                    Text(stringResource(R.string.here_yes), fontWeight = FontWeight.Bold)
                }
            },
            dismissButton = {
                com.rahalgo.ui.DialogDismissButton(onClick = { send(true) }) {
                    Text(stringResource(R.string.here_no))
                }
            },
        )
    }

    // **وإفراغُ السلّة يُسأل قبله** (تدقيقُ ٢٠٢٦-١٠-٢٧) — ضغطةٌ غلطٌ تطيّر سلّةً كاملة.
    var askClear by rememberSaveable { mutableStateOf(false) }
    if (askClear) {
        com.rahalgo.ui.ConfirmDialog(
            title = stringResource(R.string.cart_clear_title),
            body = stringResource(R.string.cart_clear_body),
            confirm = stringResource(R.string.cart_clear_yes),
            onConfirm = { Cart.clear() },
            onDismiss = { askClear = false },
        )
    }

    // ══════════════════════════════════════════════════════════════════
    // **والإجماليُّ وزرُّ الإرسال في شريطٍ ثابتٍ تحت** (تدقيقُ التصميم ٢٠٢٦-١٠-٢٧)
    // ══════════════════════════════════════════════════════════════════
    //
    // **كان الزرُّ في آخر صفحةٍ طويلة** — عنوانٌ وكودٌ ودفعٌ وملاحظات — فيُمرَّر
    // إليه، **وإن كان معطّلاً لم يُعرف لماذا.** فصار الإجماليُّ والزرُّ ثابتين،
    // **وسببُ التعطيل سطرٌ فوقهما.** **والتفاصيلُ تبقى في الصفحة كما هي.**
    // ══════════════════════════════════════════════════════════════════
    // **والصنفُ الذي يمنع الإرسالَ يُعلَّم في سطره** (قرارُ المالك ٢٠٢٦-١٠-٣٠)
    // ══════════════════════════════════════════════════════════════════
    //
    // **كانت السلّةُ تقول «انظر السبب في الأعلى» ولا سببَ ظاهر** والإجماليُّ «—».
    // والمحرّكُ يسمّي الصنفَ في `changes` (`product_unavailable`…) — **فيُعلَّم سطرُه
    // «غير متوفر — احذفه»، ويُسمّى السببُ تحت.** والإجماليُّ يبقى «—»: المحرّكُ لا
    // يسعّر سلّةً فيها صنفٌ معطوبٌ عمداً (`QuoteResult.Blocked`).
    val badLines: Map<String, com.rahalgo.shared.model.CartChange> = vm.changes
        .filter {
            it.type == com.rahalgo.ui.CartChanges.PRODUCT_UNAVAILABLE ||
                it.type == com.rahalgo.ui.CartChanges.PRODUCT_REMOVED ||
                it.type == com.rahalgo.ui.CartChanges.QUANTITY_INVALID
        }
        .associateBy { it.menuItemId }
    Column(Modifier.fillMaxSize()) {
    Screen(Modifier.weight(1f)) {
        // **ولا سطرَ شرحٍ تحت العنوان** (قرارُ المالك ٢٠٢٦-١٠-٣٠).
        ScreenTitle(stringResource(R.string.cart_title))

        // **والخطأُ لا يُرسم هنا** — يُرسم فوق زرّ الطلب. انظر أدناه.
        Spacer(Modifier.height(Rahal.space.xs))
        com.rahalgo.ui.RahalCard(variant = com.rahalgo.ui.CardVariant.Outlined) {
            // **اسمُ المتجر فوق أصنافه** (قرارُ المالك ٢٠٢٦-١١-١١) — والسلّةُ بأكثر من متجرٍ تُجمَّع أصنافُها
            // تحت كلّ متجر بترتيب دخولها. (لا شعارَ: صنفُ السلّة لا يحمله.)
            Cart.lines.groupBy { it.item.merchantId.ifBlank { it.item.merchantName.orEmpty() } }.values.forEach { group ->
            CartStoreHeader(group.first().item.merchantName.orEmpty())
            group.forEach { line ->
                val bad = badLines[line.item.id]
                Row(
                    Modifier
                        .fillMaxWidth()
                        .then(
                            if (bad != null) {
                                Modifier
                                    .clip(Rahal.shape.sm)
                                    .background(Rahal.colors.danger.copy(alpha = 0.08f))
                            } else {
                                Modifier
                            },
                        ),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    // **وصورةٌ مصغّرةٌ أوّلَ السطر** (تدقيقُ التصميم ٢٠٢٦-١٠-٢٧) — اسمٌ وسعرٌ بلا
                    // صورةٍ يُقرأ جدولاً، **والصورةُ تقول «هذا ما اخترتُه» بلمحة.**
                    com.rahalgo.ui.RemoteImage(
                        url = media(line.item.imageThumbUrl ?: line.item.imageUrl),
                        name = line.item.name,
                        modifier = Modifier
                            .padding(vertical = Rahal.space.sm)
                            .size(Rahal.size.thumb)
                            .clip(Rahal.shape.sm),
                    )
                    Spacer(Modifier.size(Rahal.space.md))
                    Column(Modifier.weight(1f)) {
                        Text(
                            line.item.name,
                            style = Rahal.type.cardTitle,
                            color = Rahal.colors.ink,
                            maxLines = 2,
                            overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
                        )
                        // **وما اختاره يُقال تحت اسمه** — **وسطران
                        // متطابقان في السلّة بلا فرقٍ مكتوبٍ يُقرآن
                        // تكراراً**، فيُحذف أحدُهما وهو المقصود.
                        if (line.options.isNotEmpty()) {
                            Text(
                                line.options.joinToString("، ") { it.name },
                                color = Rahal.colors.inkMuted,
                                style = Rahal.type.caption,
                            )
                        }
                        // **وسعرُ الحبّة تحت الاسم** (قرارُ المالك ٢٠٢٦-١١-١١) — والمجموعُ في آخر السطر.
                        Text(
                            stringResource(R.string.cart_unit_price, money(line.unitPrice)),
                            color = Rahal.colors.inkMuted,
                            style = Rahal.type.caption,
                        )
                        // **وصنفٌ بالدولار يُقال دولارُه تحت اسمه** (طلبُ المالك ٢٠٢٦-١١-٠٧) —
                        // والليرةُ في عمود السعر، وهي ما يُدفع.
                        // **والسعرُ أكبرُ وفي العمود نفسِه مع الاسم والخيار** (تدقيق D13).
                        // **سعرٌ واحدٌ واضح** (إعادةُ التصميم ٢٠٢٦-١١-١١): كانت الليرةُ تُكتب مرّتين —
                        // سطرُ الليرة ثمّ «$ ≈ ل.س». **والدولارُ يمرّ بالقطعة المشتركة وحدَها.**
                        Spacer(Modifier.height(Rahal.space.xxs))
                        val usd = line.unitPriceUsd
                        if (usd != null) {
                            com.rahalgo.ui.DualPrice(
                                usd * line.qty,
                                line.unitPrice * line.qty,
                                style = Rahal.type.cardTitle,
                            )
                        } else {
                            LinePrice(money(line.unitPrice * line.qty))
                        }
                        bad?.let { c ->
                            Text(
                                text = when {
                                    c.type == com.rahalgo.ui.CartChanges.QUANTITY_INVALID ->
                                        stringResource(R.string.cart_line_qty_invalid)
                                    c.option.isNotBlank() ->
                                        stringResource(R.string.cart_line_option_unavailable, c.option)
                                    else -> stringResource(R.string.cart_line_unavailable)
                                },
                                color = Rahal.colors.danger,
                                fontWeight = FontWeight.Bold,
                                style = Rahal.type.caption,
                            )
                        }
                    }
                    Spacer(Modifier.size(Rahal.space.sm))
                    // **والعدُّ يُبدَّل هنا** — ومن أراد صنفين لا يعود إلى السوق ليضغط مرّتين.
                    // **والسعرُ والعدّادُ والحذفُ في مكانٍ واحدٍ آخرَ السطر** (قرارُ المالك ٢٠٢٦-١٠-٣٠)
                    // — كلُّ سطرٍ بالترتيب نفسِه، صنفاً كان أو مشروباً.
                    LineControls(
                        qty = line.qty,
                        onLess = { Cart.setQty(line.key, line.qty - 1) },
                        onMore = { Cart.setQty(line.key, line.qty + 1) },
                    )
                }
                RahalDivider()
            }
            }
            // ══════════════════════════════════════════════════════════
            // **والمشروباتُ كلُّها تحت الأصناف — سطرٌ لكلّ مشروب** (قرارُ المالك ٢٠٢٦-١٠-٣٠)
            // ══════════════════════════════════════════════════════════
            //
            // عيرانٌ مع «عادي» وعيرانٌ مع «دبل» سطرٌ واحدٌ بعددهما. **و«+» و«−» على أوّل
            // سطرٍ يحمله، وسلّةُ الحذف ترفعه من كلّ الأصناف.** ويبقى محفوظاً في سطر صنفه.
            Cart.drinkRows().forEach { d ->
                Row(
                    Modifier.fillMaxWidth().padding(vertical = Rahal.space.xs),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    // **بعرض صورة الصنف** — فتصطفّ الأسماءُ تحت بعضها.
                    Box(Modifier.width(Rahal.size.thumb), contentAlignment = Alignment.Center) {
                        com.rahalgo.ui.DrinkThumb(media(d.thumb))
                    }
                    Spacer(Modifier.size(Rahal.space.md))
                    Column(Modifier.weight(1f)) {
                        Text(
                            d.name,
                            color = Rahal.colors.ink,
                            style = Rahal.type.cardTitle,
                        )
                        LinePrice(money(d.total))
                    }
                    Spacer(Modifier.size(Rahal.space.sm))
                    LineControls(
                        qty = d.qty,
                        onLess = { if (d.qty <= 1) Cart.removeDrink(d.name) else Cart.lessDrink(d.name) },
                        onMore = { Cart.moreDrink(d.name) },
                        moreEnabled = Cart.canMoreDrink(d),
                    )
                }
                RahalDivider()
            }
        }

        // **وإفراغُ السلّة كلِّها — تحت الأصناف مباشرةً حيث يُرى** (قرارُ المالك ٢٠٢٦-١٠-٣٠).
        // **وإفراغُ السلّة كلِّها** — (طلبُ المالك ٢٠٢٦-٠٨-١٨).
        //
        // **ونصٌّ لا زرٌّ مملوء**: فعلٌ يُندَم عليه لا يُوضع في زرٍّ
        // يلمع، **ومن أفرغها بالخطأ يعيد بناءها صنفاً صنفا.**
        // **«إفراغ السلة» فعلٌ هادئ (تدقيق D13)**: كان زرّاً أحمر مؤطَّراً يلفت العينَ أكثر من
        // «اطلب». **نصٌّ رماديٌّ بأيقونة، ولا يظهر مع سطرٍ واحدٍ** (سلّةُ سطره تكفي — فلا حذفَ مكرَّر).
        if (Cart.lines.size + Cart.drinkRows().size > 1) {
            Spacer(Modifier.height(Rahal.space.xs))
            com.rahalgo.ui.RahalTextButton(onClick = { askClear = true }) {
                Icon(
                    painter = painterResource(com.rahalgo.ui.R.drawable.ic_trash),
                    contentDescription = null,
                    tint = Rahal.colors.inkMuted,
                    modifier = Modifier.size(Rahal.icon.xs),
                )
                Spacer(Modifier.size(Rahal.space.sm))
                Text(stringResource(R.string.cart_clear), color = Rahal.colors.inkMuted)
            }
        }

        // **ولا «يُطلب معه» في السلّة** (قرارُ المالك ٢٠٢٦-١٠-١٤): «الزبون يخربط،
        // ما يعرف ليش هي بسلّته» — **السلّةُ ما اختاره هو وحدَه.**

        // ══════════════════════════════════════════════════════════════
        // **والعنوانُ من حسابه لا من حقلٍ يُملأ كلَّ مرّة**
        // ══════════════════════════════════════════════════════════════
        //
        // (طلبُ المالك ٢٠٢٦-٠٨-١٨.) **والبابُ هو بابُ الشريط نفسُه** —
        // **ولوحتان تفترقان يومَ تُزاد فيهما ميزة.**
        Spacer(Modifier.height(Rahal.space.md))
        AddressCard(address) { DeliveryAddress.open() }

        // ══════════════════════════════════════════════════════════════
        // **وكودُ الخصم يُطبَّق بزرٍّ ويُرى أثرُه فورا**
        // ══════════════════════════════════════════════════════════════
        //
        // (طلبُ المالك ٢٠٢٦-٠٨-١٨: «كودُ الخصم أضف إليه زرَّ تطبيق…
        //  بحيث النتيجةُ تظهر بشكلٍ فوريٍّ للمستخدم».)
        //
        // **وكان يُرسَل مع الطلب وحدَه** — **فيعرف أثرَه بعد أن يطلب**،
        // ومن كتب كوداً منتهياً دفع ثمناً ظنّه أقلّ.
        Spacer(Modifier.height(Rahal.space.md))
        Row(
            horizontalArrangement = Arrangement.spacedBy(Rahal.space.sm),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            OutlinedTextField(
                value = vm.promo,
                onValueChange = vm::typePromo,
                label = { Text(stringResource(R.string.cart_promo)) },
                singleLine = true,
                modifier = Modifier.weight(1f),
            )
            RahalButton(
                onClick = vm::applyPromo,
                enabled = !vm.promoBusy && vm.promo.isNotBlank(),
            ) { Text(stringResource(R.string.cart_promo_apply)) }
        }

        // **والنتيجةُ تحت الحقل** — **ورسالةٌ تطفو تنصرف بعد ثوانٍ**،
        // وهذه تبقى ما دام الكودُ مكتوبا.
        // **وكلُّ رفضٍ بسببه، والتوصيلُ المجانيّ باسمه** (قرارُ المالك ٢٠٢٦-١٠-١٥) —
        // كانت «الكود غير صالح أو منتهي» لكلّ رفض، و«خصم ٠» لكود التوصيل المجانيّ.
        vm.promoResult?.let { r ->
            Spacer(Modifier.height(Rahal.space.sm))
            val ctx = LocalContext.current
            Text(
                text = when {
                    r.valid && r.kind == "free_delivery" && r.discount == 0L ->
                        stringResource(R.string.cart_promo_free_delivery)
                    r.valid -> stringResource(R.string.cart_promo_ok, money(r.discount))
                    r.reason.isNotEmpty() -> promoReasonText(ctx, r.reason, r.minOrder)
                    else -> stringResource(R.string.cart_promo_bad)
                },
                color = if (r.valid) Rahal.colors.success else Rahal.colors.danger,
                style = Rahal.type.caption,
            )
        }

        // ══════════════════════════════════════════════════════════════
        // **ملاحظةٌ للمتجر — «بلا بصل»** (قرارُ المالك ٢٠٢٦-١١-١١)
        // ══════════════════════════════════════════════════════════════
        //
        // اختياريةٌ وحتّى مئتي حرف، وتصل مع الطلب إلى المتجر (`notes`).
        Spacer(Modifier.height(Rahal.space.md))
        OutlinedTextField(
            value = vm.notes,
            onValueChange = { vm.notes = it.take(CartViewModel.NOTES_MAX) },
            label = { Text(stringResource(R.string.cart_note_label)) },
            placeholder = { Text(stringResource(R.string.cart_note_hint)) },
            maxLines = 3,
            modifier = Modifier.fillMaxWidth(),
        )

        // ══════════════════════════════════════════════════════════════
        // **والدفعُ نقدٌ أو محفظة — ولا خليط**
        // ══════════════════════════════════════════════════════════════
        //
        // **وخليطٌ يعني رقمين يُتابَعان في دفترين** — قرارُ المالك
        // بحذفه قائم.
        // **وطريقةُ الدفع تُقرأ اختياراً** — (طلبُ المالك
        // ٢٠٢٦-٠٨-١٨: «نقداً عند التسليم ومن محفظتي، اجعلها واضحةً
        // أنّها أزرارُ اختيار»).
        //
        // **والرقاقةُ تُقرأ وسماً لا زرّا**: صغيرةٌ رماديّةٌ بلا دائرة،
        // **فلا يُعرف أنّ فيها خياراً حتّى تُضغط بالصدفة.**
        // ══════════════════════════════════════════════════════════════
        // **وأهليّةُ المحفظة من الإجماليّ المستحقِّ الموثوق** (`CUST-WAL-011..014`)
        // ══════════════════════════════════════════════════════════════
        //
        // **الرصيدُ < المستحقِّ ⇒ الخيارُ معطّلٌ ظاهراً، ويُقال الرصيدُ والسبب**
        // — لا يُنتظَر رفضُ المحرّك بعد الضغط. **والمساواةُ صالحة** (`>=`).
        // **ويُعاد التقييمُ متى تبدّل الإجماليّ** (تسعيرة/سعر/توصيل/كود/عنوان)
        // **أو الرصيد** (إنعاش/شحن) — كلاهما حالةٌ مُراقَبة. **والمحرّكُ يبقى
        // الحاكمَ الأخير** (يرفض الناقصَ مهما فعل عميلٌ معدَّل).
        val q0 = vm.priced
        val cut0 = vm.promoResult?.takeIf { it.valid }
        val payableTotal: Long? = q0?.takeUnless { it.blocked }?.let {
            val fee0 = cut0?.deliveryFee ?: it.deliveryFee
            if (cut0 == null) it.total else maxOf(0L, it.subtotal + fee0 - cut0.discount)
        }
        // **والمحفظةُ لا تُعرض أصلاً حتّى يغطّي رصيدُها الإجماليَّ** (قرارُ المالك ٢٠٢٦-١٠-٣٠) —
        // ولا إجماليَّ بعد ⇒ لا محفظة. وإن صار الرصيدُ كافياً ظهرت.
        //
        // **ثلاثُ طرق دفع** (قرارُ المالك ٢٠٢٦-١١-٢٠): كاش · التوصيل من المحفظة والباقي كاش (حين يغطّي
        // الرصيدُ الأجرة) · الكل من المحفظة (حين يغطّي الرصيدُ الإجماليَّ كلَّه). مرآةُ موقع الزبون.
        val fee0 = q0?.let { cut0?.deliveryFee ?: it.deliveryFee } ?: 0L
        val deliveryPart = payableTotal?.let { minOf(fee0, it) } ?: 0L
        val deliveryOk = payableTotal != null && deliveryPart > 0 && walletBalance >= deliveryPart
        val fullOk = payableTotal != null && payableTotal > 0 && walletBalance >= payableTotal
        val walletBlocked = !deliveryOk && !fullOk
        // **وخيارٌ معطّلٌ لا يبقى مختاراً** — من اختار المحفظةَ ثمّ ارتفع
        // الإجماليُّ فوق رصيده يُعاد إلى النقد، فلا يُرسَل بما لا يُقبَل.
        LaunchedEffect(deliveryOk, fullOk) {
            if ((vm.walletScope == "delivery" && !deliveryOk) || (vm.walletScope == "full" && !fullOk)) {
                vm.walletScope = "none"
            }
        }
        // **والإكرامية للمحفظة وحدَها** — الرجوعُ للنقد يصفّرها.
        LaunchedEffect(vm.walletScope) { if (vm.walletScope == "none") vm.tip = 0L }
        // **سطرُ الدفع بطاقةٌ تحت عنوانها (تدقيق D13)** — كان سطراً عارياً يضيع بين الحقول.
        // **شام كاش عند الاستلام** — يظهر حين يفعّله المالك (`pay_on_delivery_enabled`).
        val shamOn = com.rahalgo.ui.rememberShamcashInfo()?.payOnDeliveryEnabled == true
        LaunchedEffect(shamOn, fullOk) {
            if (!shamOn || vm.walletScope == "full") vm.payShamcash = false
        }
        com.rahalgo.ui.SectionHeader(stringResource(R.string.ord_payment))
        com.rahalgo.ui.RahalCard(variant = com.rahalgo.ui.CardVariant.Outlined) {
        if (walletBlocked && !shamOn) {
            // **سطرٌ واحدٌ لا خيارٌ مطفأٌ ولا «رصيدك لا يكفي»** (قرارُ المالك ٢٠٢٦-١٠-٣٠).
            Text(
                stringResource(R.string.ord_pay_cash_only),
                color = Rahal.colors.ink,
                style = Rahal.type.body,
            )
        } else {
            Column(verticalArrangement = Arrangement.spacedBy(Rahal.space.sm)) {
                PayChoice(
                    text = stringResource(R.string.cart_cash),
                    on = vm.walletScope == "none" && !vm.payShamcash,
                    modifier = Modifier.fillMaxWidth(),
                ) { vm.walletScope = "none"; vm.payShamcash = false }
                if (shamOn) {
                    PayChoice(
                        text = stringResource(R.string.sham_pay_option),
                        on = vm.walletScope == "none" && vm.payShamcash,
                        modifier = Modifier.fillMaxWidth(),
                    ) { vm.walletScope = "none"; vm.payShamcash = true }
                }
                if (fullOk) {
                    PayChoice(
                        text = stringResource(R.string.cart_wallet_full),
                        on = vm.walletScope == "full",
                        modifier = Modifier.fillMaxWidth(),
                    ) { vm.walletScope = "full"; vm.payShamcash = false }
                }
                if (deliveryOk && payableTotal != null) {
                    PayChoice(
                        text = stringResource(R.string.cart_wallet_delivery),
                        on = vm.walletScope == "delivery",
                        modifier = Modifier.fillMaxWidth(),
                    ) { vm.walletScope = "delivery"; vm.payShamcash = false }
                    if (vm.walletScope == "delivery") {
                        Text(
                            stringResource(
                                R.string.cart_wallet_delivery_hint,
                                money(deliveryPart), money(payableTotal - deliveryPart),
                            ),
                            color = Rahal.colors.inkMuted,
                            style = Rahal.type.caption,
                        )
                    }
                }
            }
        }
        // **إكرامية الكابتن** — تظهر مع المحفظة (الكل/التوصيل) إن فُعّلت من المنصّة.
        if (vm.walletScope != "none") {
            Spacer(Modifier.height(Rahal.space.md))
            TipChooser(tip = vm.tip, onTip = { vm.tip = it })
        }
        }
        // ══════════════════════════════════════════════════════════════
        // **جملةٌ واحدةٌ موجزةٌ بالرصيد** (تصحيحُ المالك ٢٠٢٦-٠٩-٢١)
        // ══════════════════════════════════════════════════════════════
        //
        // **سطران يكرّران المعنى ويُوهمان أنّ الطلبَ كلَّه متعذّر** — والصوابُ
        // جملةٌ واحدةٌ تحمل الرصيدَ: «رصيد محفظتك ٠ ل.س غير كافٍ لإتمام الطلب».
        // **والنقدُ عند الاستلام بديلٌ صالحٌ للسلّة العاديّة دائماً** (خيارُ
        // النقد غيرُ محكومٍ هنا) — **فيُقال صراحةً أنّ بابَ الدفعِ لم يُغلَق.**
        // (ولو مُنع النقدُ لطلبٍ ما لَما ظهر هذا السطر — الخيارُ نفسُه يغيب.)
        // **ولا «رصيدك لا يكفي» ولا «ادفع نقداً»** — المحفظةُ تغيب بصمت (قرارُ المالك ٢٠٢٦-١٠-٣٠).


        com.rahalgo.ui.SectionHeader(stringResource(R.string.cart_summary_title))
        com.rahalgo.ui.RahalCard(variant = com.rahalgo.ui.CardVariant.Outlined) {
            // **والمعروضُ من تسعيرة المحرّك متى وُجدت لا من أسعار السلّة المخزَّنة**
            // — `CUST-DEF-005`: `Cart.subtotal` يُجمَع من `unitPrice` المحفوظ ساعةَ
            // الإضافة ويبقى بعد إعادة التشغيل، **فسعرٌ تبدّل يجعل المعروضَ غيرَ
            // المحسوب.** والمحرّكُ هو الحقيقة (`priceItems`)، وتردّها التسعيرةُ في
            // `priced`. **وقبل أوّل تسعيرةٍ وحدَها يُعرض المخزَّنُ مؤقّتاً.**
            val q = vm.priced
            KeyValue(
                stringResource(R.string.ord_subtotal),
                if (q?.blocked == true) "—" else money(q?.subtotal ?: Cart.subtotal),
            )
            if (q == null) {
                // **ولا يُخمَّن التوصيل** — رقمٌ مخمَّنٌ أسوأُ من لا رقم.
                //
                // **والنصُّ يقول ما ينقص** — (شكوى المالك ٢٠٢٦-٠٨-١٨:
                // «تفاجأتُ بشيءٍ يقول حدّد موقعك ليُحسب التوصيل»):
                // **والموقعُ لم يعد يُلتقط هنا** — العنوانُ المحفوظ يحمل
                // نقطتَه، **فالناقصُ عنوانٌ لا موقع.**
                Text(
                    text = stringResource(R.string.cart_need_address),
                    color = Rahal.colors.inkMuted,
                    style = Rahal.type.caption,
                )
            } else if (q.blocked) {
                // **سلّةٌ موقوفةٌ لا مجموعَ لها** (تدقيقُ ٢٠٢٦-١٠-٢٨) — المحرّكُ يردّ الأرقامَ
                // صفراً عمداً (`QuoteResult.Blocked`). والإجماليُّ «—» في الشريط تحت وحدَه.
            } else {
                // ══════════════════════════════════════════════════════
                // **والحسمُ يُطرح من الإجماليّ فورَ تطبيقه**
                // ══════════════════════════════════════════════════════
                //
                // (طلبُ المالك ٢٠٢٦-٠٨-١٨: «الحسمُ وقتَ الكود يجب أن
                //  يظهر مباشرةً على السعر بالسلّة أيضاً».)
                //
                // **وكان يُعرض سطراً تحت الحقل ولا يمسّ الإجماليّ** —
                // **فيقرأ الزبونُ «خصم ٥٠٠» ثمّ يرى الإجماليَّ كما هو**،
                // فلا يعرف أوقع الخصمُ أم لا.
                //
                // **والتوصيلُ يتبع الكودَ أيضاً**: كودٌ يُلغي الأجرة
                // يردّها صفراً في `deliveryFee` — **وقراءةُ الخصم
                // وحدَه تُخفي أثرَه.**
                val cut = vm.promoResult?.takeIf { it.valid }
                val fee = cut?.deliveryFee ?: q.deliveryFee
                // **وزيادةُ المتجر الثاني سطرٌ وحدَها** (٢٠٢٦-١٠-١٤) — رقمٌ واحدٌ يرتفع
                // بلا تفسيرٍ يُقرأ زيادةً بلا سبب.
                // **ويبقى سطرُه ولو انطبق كود** (تدقيقُ المنطق ٢٠٢٦-١٠-٢٧) — كان يختفي مع
                // أيّ كود، **وكودُ التوصيل المجاني يصفّر `fee` فيصفّره معه.**
                val extra = q.sourcesFee.coerceIn(0, fee)
                // **وما أسقطه عرضُ التوصيل المجاني يُقال مشطوباً** (٢٠٢٦-١٠-٢٦) — **ولو مع كود
                // حسمٍ عاديّ** (تدقيقُ ٢٠٢٦-١٠-٢٧): كان أيُّ كودٍ يمحو «مجاني» فيُقرأ «0 ل.س».
                // **وكودُ التوصيل المجاني وحدَه يُغني عن العرض** — فلا يُقال الإسقاطُ مرّتين.
                val freeCode = cut?.kind == "free_delivery"
                com.rahalgo.customer.DeliveryFeeRow(
                    stringResource(R.string.ord_delivery),
                    fee - extra,
                    if (!freeCode) q.freeWaived else 0L,
                )
                // **وجائزةُ البطاقة تُسمّى** (٢٠٢٦-١١-٢٧) — «مجاناً — بطاقة رحّال غو» أو «— كرت اليوم».
                if (!freeCode && q.freeWaived > 0 && (q.freeSource == "stamp" || q.freeSource == "daily")) {
                    Text(
                        com.rahalgo.ui.freeSourceText(q.freeSource),
                        color = Rahal.colors.success,
                        style = Rahal.type.caption,
                    )
                }
                if (extra > 0) {
                    KeyValue(stringResource(R.string.src_fee_line), money(extra))
                }
                // **ورصيدُ الجوائز سطرٌ وحدَه** (٢٠٢٦-١١-٢٣) — والإجماليُّ من المحرّك بعده.
                if (q.prizeDiscount > 0) {
                    KeyValue(
                        stringResource(R.string.ord_prize_discount),
                        "− " + money(q.prizeDiscount),
                        valueColor = Rahal.colors.success,
                    )
                }
                if (cut != null && cut.discount > 0) {
                    KeyValue(
                        stringResource(R.string.ord_discount),
                        "− " + money(cut.discount),
                        valueColor = Rahal.colors.success,
                    )
                }
                // **والإكراميةُ سطرٌ بالملخّص** (مراجعةُ المحاكي ٢٠٢٦-١١-٢٥) — **تنحجز وحدَها ولا تدخل
                // إجماليَّ الطلب**، فتُقال هنا لئلّا يُفاجأ الزبونُ بنقصِ محفظته.
                if (vm.tip > 0 && vm.walletScope != "none" && !vm.payShamcash) {
                    KeyValue(stringResource(R.string.tip_order_line), money(vm.tip))
                }
                // ══════════════════════════════════════════════════════
                // **والإجماليُّ يطابق ما يُحاسَب به حرفاً** (`CUST-DEF-005`)
                // ══════════════════════════════════════════════════════
                //
                // **المحرّكُ يحاسب** `max(0, subtotal - discount + deliveryFee)`
                // (`service.go`) — **فيُعكَس هنا حرفاً**:
                //
                // • **بلا كودٍ**: `q.total` (وهو `subtotal + deliveryFee` من
                //   التسعيرة، ≥ 0) — **رقمُ المحرّك حرفاً، لا يُعاد اشتقاقُه.**
                // • **مع كودٍ**: من مكوّنات المحرّك بأرضيّته —
                //   `max(0, q.subtotal + fee - cut.discount)`. **ولا `q.total -
                //   discount`**: كودُ التوصيل المجّاني يُصفّر الأجرةَ في `fee`
                //   **و`q.total` يحملها**، فطرحُ الخصمِ وحدَه يُبقي أجرةً أُلغيت.
                // • **الأرضيّةُ لازمةٌ**: `promo_codes.value` بلا سقفٍ أعلى،
                //   **فنسبةٌ فوق ١٠٠ تجعل الخصمَ أكبرَ من المجموع** — يُصفّره
                //   المحرّكُ، **فيُصفّره العرضُ.**
                //
                // **والخصمُ محسوبٌ على `q.subtotal` عينِه** (`applyPromo`)
                // **بمعادلة المحرّك نفسِها** (`validatePromo`) — فلا يفترقان.
                // **والإجماليُّ أبرزُ سطرٍ تحت خطٍّ فاصل** (تدقيقُ التصميم ٢٠٢٦-١٠-٢٧) — كان
                // بحجم باقي الأسطر ولونُه وحدَه يفرّقه.
                // **والإجماليُّ مرّةً واحدة — في الشريط الثابت جنب «أرسل الطلب»** (قرارُ المالك
                // ٢٠٢٦-١٠-٣٠): كان يُكتب هنا وهناك. **وبمعادلته نفسِها** (`barTotal`).
            }
        }

        // ══════════════════════════════════════════════════════════════
        // **وسببٌ واحدٌ يُعرَض بسياسةٍ واحدة** (`AV`، ٢٠٢٦-٠٩-١٤)
        // ══════════════════════════════════════════════════════════════
        //
        // **وكانت الشاشةُ تفرّق الأسبابَ بنفسها** — فرعٌ لخارج النطاق
        // وفرعٌ لوقت المنطقة وثالثٌ لحال المنصّة. **ومن أضاف سبباً
        // رابعاً يضيفه هنا وينساه في شاشةٍ أخرى.**
        //
        // **فصار المحرّكُ يقول السببَ و`ServiceReason` ترسمه** —
        // **وموضعٌ واحدٌ لكلّ الشاشات.**
        // **«أسعاره ممكن تتغيّر»** — تنبيهٌ إعلاميّ قبل التأكيد، لا يمسّ سعراً (قرارُ المالك ٢٠٢٦-١٢-٠٦).
        if (Cart.lines.any { it.item.priceMayChange }) {
            Spacer(Modifier.height(Rahal.space.sm))
            Note(stringResource(R.string.store_price_may_change), Rahal.colors.accent)
        }
        val av = vm.priced?.availability
        if (av != null && !av.available) {
            Spacer(Modifier.height(Rahal.space.sm))
            Note(
                com.rahalgo.ui.ServiceReason.text(
                    LocalContext.current,
                    reason = av.reason,
                    message = av.message,
                    placeName = av.placeName,
                    nextAvailableAt = av.nextAvailableAt,
                ),
                Rahal.colors.danger,
            )
        } else if (vm.priced?.outOfZone == true) {
            // **وعميلٌ يكلّم محرّكاً لا يرسل الحالَ يبقى كما كان.**
            Spacer(Modifier.height(Rahal.space.sm))
            Note(stringResource(R.string.cart_out_of_zone), Rahal.colors.danger)
        }

        // ══════════════════════════════════════════════════════════════
        // **وزرُّ نيّةِ التوسّع — بالسياسة المركزيّة لا بشرطٍ هنا** (`CR`)
        // ══════════════════════════════════════════════════════════════
        //
        // **ومن مُنع لسببٍ زمنيٍّ لا يُدعى إلى طلب منطقته** —
        // **`ctaKind` تردّ فراغاً فلا يُرسَم شيء.**
        val ctaReason = av?.takeIf { !it.available }?.reason.orEmpty()
        if (com.rahalgo.ui.ServiceReason.ctaKind(ctaReason).isNotEmpty() && address != null) {
            Spacer(Modifier.height(Rahal.space.sm))
            if (vm.demandDone) {
                Note(
                    com.rahalgo.ui.ServiceReason.ctaDoneText(LocalContext.current, ctaReason),
                    Rahal.colors.brand,
                )
            } else {
                RahalButton(
                    onClick = {
                        vm.sendDemand(ctaReason, address.text, address.lat, address.lng)
                    },
                    enabled = !vm.demandBusy,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text(
                        if (vm.demandBusy) {
                            stringResource(R.string.cta_sending)
                        } else {
                            com.rahalgo.ui.ServiceReason.ctaText(
                                LocalContext.current, ctaReason, av?.placeName.orEmpty(),
                            )
                        },
                    )
                }
            }
        }

        // **ووقتُ المنطقة صار أحدَ أسباب السياسة أعلاه** (`AV`) —
        // **ويبقى هذا لعميلٍ يكلّم محرّكاً لا يرسل الحال.**
        if (vm.priced?.availability == null && vm.priced?.zoneClosed == true) {
            Spacer(Modifier.height(Rahal.space.sm))
            com.rahalgo.ui.ServiceClosedBanner(zoneClosedText(LocalContext.current, vm.priced))
        }

        // ══════════════════════════════════════════════════════════════
        // **وخارجَ الدوام يُقال كذلك — ويُقال متى نعود** (`PH`)
        // ══════════════════════════════════════════════════════════════
        //
        // **ونصُّ المالك يغلب نصَّ التطبيق** — **ونصٌّ في حزمةٍ لا
        // يُصحَّح إلّا بنشرٍ في المتجر.**
        //
        // **ولا يُخترَع موعدٌ**: **خادمٌ لا يعرف متى يعود لا يُنطَق
        // عنه** — **و«نعود قريباً» أصدقُ من ساعةٍ لا نفي بها.**
        if (!Serving.available) {
            Spacer(Modifier.height(Rahal.space.sm))
            com.rahalgo.ui.ServiceClosedBanner(servingText(LocalContext.current))
        } else if (!Serving.ordersOpen) {
            // **ومفتاحُ «طلبات الزبون» من اللوحة** (`launch.customer_orders`، تدقيقُ ٢٠٢٦-١٠-٢٧)
            // — كان التطبيقُ لا يقرؤه فيُرَدّ الطلبُ بعد ملء السلّة. **ونصُّ المالك يغلب.**
            Spacer(Modifier.height(Rahal.space.sm))
            com.rahalgo.ui.ServiceClosedBanner(
                Serving.launchNotice.trim().ifEmpty { stringResource(R.string.cart_orders_closed) },
            )
        }

        // ══════════════════════════════════════════════════════════════
        // **وسلّةٌ من متاجرَ أكثرَ من المسموح تُقال قبل الإرسال** (تدقيقُ ٢٠٢٦-١٠-٢٧)
        // ══════════════════════════════════════════════════════════════
        //
        // **وتقع من شاشة العروض** أو من سلّةٍ قديمة — والسوقُ وحدَه يحرسها لحظةَ
        // الإضافة (`SourceNotice`). **فكان المحرّكُ يردّها برسالةٍ عامّة.**
        if (vm.priced?.tooManySources == true) {
            Spacer(Modifier.height(Rahal.space.sm))
            Note(tooManySourcesText(vm.priced?.maxSources ?: 1), Rahal.colors.danger)
        }

        // ══════════════════════════════════════════════════════════════
        // **والخطأُ يُقال حيث تقع العين — فوق الزرّ**
        // ══════════════════════════════════════════════════════════════
        //
        // (بلاغُ المالك ٢٠٢٦-٠٨-٢٥: «رسالة رصيدك لا يكفي عند الدفع
        //  بالمحفظة تظهر بمكانٍ لا يراه المستخدم، فلا يعرف سببَ عدم
        //  اكتمال الطلب».)
        //
        // **وكان يُرسم تحت عنوان الشاشة** — والزرُّ في أسفلها بعد
        // الأصناف والعنوان والدفع. **فيضغط الزرَّ فتظهر الرسالةُ فوق
        // شاشتين، ولا يرى إلّا زرّاً لم يفعل شيئا.**
        //
        // **وخطأٌ لا يُرى كأنّه لم يقع** — والمستخدمُ يعيد الضغطَ ثمّ
        // يخرج.
        if (vm.error.isNotEmpty()) {
            Spacer(Modifier.height(Rahal.space.md))
            Note(vm.error, Rahal.colors.danger)
            // ══════════════════════════════════════════════════════════════
            // **وسقفُ الدفع نقداً يُتبَع ببابِ خروجٍ لا برسالةٍ صمّاء** (`COD`)
            // ══════════════════════════════════════════════════════════════
            //
            // **البديلان حاضران**: المحفظةُ خيارٌ فعّالٌ فوق إن غطّت، **وبابُ
            // واتساب للدعم برسالةٍ مهيّأة** — والرقمُ مركزيٌّ من المنصّة
            // (`ContactPage` تقرؤه كذلك) لا مكتوبٌ هنا. **ولا يُعرَض إن لم
            // يصل الرقمُ بعد** فلا زرَّ ميّت.
            if (vm.errorCode == "cod_limit_exceeded") {
                val wa = vm.supportWhatsapp.filter(Char::isDigit)
                if (wa.isNotEmpty()) {
                    val ctx = LocalContext.current
                    val prefill = stringResource(R.string.cod_whatsapp_prefill)
                    Spacer(Modifier.height(Rahal.space.sm))
                    RahalTextButton(onClick = {
                        val url = "https://wa.me/" + wa + "?text=" + android.net.Uri.encode(prefill)
                        runCatching {
                            ctx.startActivity(
                                android.content.Intent(
                                    android.content.Intent.ACTION_VIEW,
                                    android.net.Uri.parse(url),
                                ),
                            )
                        }
                    }) {
                        Text(stringResource(R.string.cta_contact_whatsapp))
                    }
                }
            }
        }

        // ══════════════════════════════════════════════════════════════
        // **ولا يُقال «فشل» لما لا يُدرى — ويُقال «لا ندري» صريحاً** (`PC-8`)
        // ══════════════════════════════════════════════════════════════
        //
        // **انقطاعُ الشبكةِ في منتصف الإرسال ليس حسماً**: قد يكون الطلبُ
        // قُيِّد وضاع الجواب. **وكان `uncertain` يُضبط ولا يُعرض** — فيرى
        // صاحبُه رسالةَ خطأٍ عامّةً فيعيد الضغطَ **فيصير طلبُه طلبين.**
        //
        // **فيُقال له صراحةً «لا ندري» ويُوجَّه إلى «طلباتي» قبل إعادة
        // الإرسال** — فلا يُنشئ ثانياً ما قد نجح أوّلاً.
        if (vm.uncertain) {
            Spacer(Modifier.height(Rahal.space.sm))
            Note(stringResource(R.string.cart_uncertain), Rahal.colors.danger)
            // **والخروجُ بإقرارٍ صريحٍ لا بتعديلٍ صامت** (`CAF-02`): **من
            // تحقّق من «طلباتي» ولم يجد طلبَه يبدأ محاولةً جديدةً عن قصد** —
            // **فيُمحى المفتاحُ القديم**، ولا يُدوَّر صامتاً فوق سابقٍ نجح.
            Spacer(Modifier.height(Rahal.space.sm))
            RahalTextButton(onClick = { vm.acknowledgeUncertain() }, tone = Tone.Danger) {
                Text(stringResource(R.string.cart_uncertain_ack))
            }
        }

        // ══════════════════════════════════════════════════════════════
        // **وما تبدّل يُقرأ كلُّه قبل أن يُضغط** (`CA`، ٢٠٢٦-٠٩-١٥)
        // ══════════════════════════════════════════════════════════════
        //
        // **ولا يُكتفى بالأوّل** — **ومن أُخبر بواحدٍ فأصلحه ثمّ
        // أُخبر بثانٍ يقرأ المنصّةَ تتلاعب به.**
        //
        // **والنصُّ من `CartChanges`** — **موضعٌ واحدٌ تقرؤه السلّةُ
        // والدفع.**
        if (vm.changes.isNotEmpty()) {
            Spacer(Modifier.height(Rahal.space.md))
            Note(stringResource(R.string.cc_review_title), Rahal.colors.danger)
            vm.changes.forEach { c ->
                Spacer(Modifier.height(Rahal.space.sm))
                Note(
                    com.rahalgo.ui.CartChanges.text(LocalContext.current, c),
                    Rahal.colors.ink,
                )
            }
            if (!vm.canSubmit) {
                Spacer(Modifier.height(Rahal.space.md))
                // **وقبولُ المبالغ المتبدّلة زرٌّ أخضرُ ممتلئ** (طلبُ المالك ٢٠٢٦-١٠-١٨)
                // — كنافذة تأكيد السعر؛ **وزرٌّ نصّيٌّ أزرقُ لا يُقرأ «موافق».**
                RahalButton(
                    onClick = { vm.acceptChanges() },
                    tone = com.rahalgo.ui.PriceConfirm.Accept,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text(stringResource(R.string.cc_review_cta))
                }
            }
        }

        // **ذيلٌ يفسح للأرقام الأخيرة (تدقيق D13)**: على ٣٦٠ بخطٍّ ١٫٣ كان الإجماليُّ يُقصّ خلف شريط الإرسال.
        Spacer(Modifier.height(Rahal.size.thumb))
    }

    // ══════════════════════════════════════════════════════════════════
    // **الشريطُ الثابت — الإجماليُّ كبيراً وزرُّ الإرسال وسببُ تعطيله**
    // ══════════════════════════════════════════════════════════════════
    //
    // **والإجماليُّ بمعادلة بطاقة الملخّص حرفاً** — رقمٌ واحدٌ في موضعين لا يفترق.
    val bq = vm.priced
    val bcut = vm.promoResult?.takeIf { it.valid }
    // **وسلّةٌ موقوفةٌ (`blocked`) لا رقمَ لها** — «—» لا «0 ل.س».
    val barTotal: Long? = bq?.takeUnless { it.blocked }?.let {
        val bfee = bcut?.deliveryFee ?: it.deliveryFee
        if (bcut == null) it.total else maxOf(0L, it.subtotal + bfee - bcut.discount)
    }
    val closedNow = !Serving.available || !Serving.ordersOpen ||
        bq?.outOfZone == true || bq?.zoneClosed == true || bq?.blocked == true ||
        bq?.availability?.available == false
    // **والسببُ يُسمّى في الشريط نفسِه** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — لا «انظر في الأعلى».
    val whyCtx = LocalContext.current
    val avBad = bq?.availability?.takeIf { !it.available }
    val why: String = when {
        vm.busy -> ""
        address == null -> stringResource(R.string.cart_why_address)
        !com.rahalgo.ui.Net.online -> stringResource(R.string.cart_why_offline)
        badLines.isNotEmpty() ->
            if (badLines.size == 1) stringResource(R.string.cart_why_unavailable)
            else stringResource(R.string.cart_why_unavailable_many, badLines.size)
        !Serving.available -> servingText(whyCtx)
        !Serving.ordersOpen ->
            Serving.launchNotice.trim().ifEmpty { stringResource(R.string.cart_orders_closed) }
        avBad != null -> avBad.let { av ->
            com.rahalgo.ui.ServiceReason.text(
                whyCtx,
                reason = av.reason,
                message = av.message,
                placeName = av.placeName,
                nextAvailableAt = av.nextAvailableAt,
            )
        }
        bq?.outOfZone == true -> stringResource(R.string.cart_out_of_zone)
        bq?.zoneClosed == true -> zoneClosedText(whyCtx, bq)
        closedNow -> stringResource(com.rahalgo.ui.R.string.cc_blocked)
        bq?.tooManySources == true -> tooManySourcesText(bq.maxSources)
        bq == null -> stringResource(R.string.cart_why_pricing)
        !vm.canSubmit -> stringResource(R.string.cart_why_review)
        else -> vm.error
    }
    // **شريطٌ ثابتٌ بشكل `BottomActionBar`** — أرضُ الصفحة وظلٌّ مرفوع وحشوةُ الحافّة. (لا يُنادى
    // `BottomActionBar` نفسُه: يضيف حشوةَ شريط النظام، والشريطُ السفليُّ للتطبيق يحجزها أصلاً.)
    Column(
        Modifier
            .fillMaxWidth()
            .shadow(Rahal.elevation.raised, clip = false)
            .background(Rahal.colors.canvas)
            .padding(horizontal = Rahal.space.gutter, vertical = Rahal.space.md),
    ) {
        if (why.isNotEmpty()) {
            Text(
                text = why,
                color = Rahal.colors.danger,
                style = Rahal.type.caption,
                maxLines = 3,
                overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
            )
            Spacer(Modifier.height(Rahal.space.sm))
        }
        Row(verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Text(
                    stringResource(R.string.ord_total),
                    color = Rahal.colors.inkMuted,
                    style = Rahal.type.label,
                )
                Text(
                    text = barTotal?.let { money(it) } ?: "—",
                    color = Rahal.colors.ink,
                    style = Rahal.type.priceLarge,
                    maxLines = 1,
                )
                // **الإجماليُّ وحدَه** (قرارُ المالك ٢٠٢٦-١١-١٣: «المجموع + التوصيل مكرر… لازم الاجمالي وبس») —
                // التفصيلُ في بطاقة الحساب فوق.
            }
            Spacer(Modifier.size(Rahal.space.md))
        RahalButton(
            // **ويُسأل قبل الإرسال «إنت هلق بعنوان التوصيل؟»** (قرارُ المالك ٢٠٢٦-١١-٢٤)
            onClick = { if (address != null) askHere = true },
            // **والاستقبالُ مغلقٌ يُعطّل الزرَّ** — **والسببُ فوقَه
            // مكتوب**: **زرٌّ باهتٌ بلا سببٍ يُقرأ عطباً.**
            // **والزرُّ يقرأ الحالَ الموحَّدة** — **وسببٌ واحدٌ يحكم.**
            // **ولا يُرسَل قبل أن يراجع ما تبدّل** (`CA-09`) —
            // **ومن أُرسل طلبُه بسعرٍ لم يره لم يوافق عليه.**
            // ══════════════════════════════════════════════════════════
            // **ومقطوعُ الشبكةِ لا يُرسِل** (`P8-L1-019` §7 · `CUST-12-021`)
            // ══════════════════════════════════════════════════════════
            //
            // **زرٌّ يُضغط بلا شبكةٍ يُطلق نداءً يعلّق ثمّ يفشل** — **فيُقرأ
            // «نجاحاً كاذباً» أو «نقرةً صامتة».** **والحالُ المركزيّةُ
            // `Net.online` تحكم** (وشريطُ الانقطاع فوقَه يقول السبب) — فلا
            // يُرسَل إلّا على شبكةٍ موثَّقة.
            // **ومفتاحُ «طلبات الزبون» وسقفُ المتاجر يحكمان أيضاً** (تدقيقُ ٢٠٢٦-١٠-٢٧).
            enabled = !vm.busy && address != null && Serving.available &&
                com.rahalgo.ui.Net.online &&
                vm.priced != null && vm.priced?.outOfZone != true &&
                vm.priced?.zoneClosed != true &&
                vm.priced?.blocked != true &&
                vm.priced?.availability?.available != false &&
                Serving.ordersOpen && vm.priced?.tooManySources != true &&
                vm.canSubmit,
            modifier = Modifier.weight(1f),
        ) {
            if (vm.busy) {
                CircularProgressIndicator(Modifier.size(Rahal.icon.sm), strokeWidth = Rahal.stroke.focus)
            } else {
                Text(stringResource(R.string.cart_send), maxLines = 1)
            }
        }
        }
    }
    }
}

/** **زرُّ الكمّيّة** — دائرةٌ ٣٦ بأيقونةٍ حقيقيّة لا حرف. */
@Composable
private fun QtyButton(icon: Int, label: String, enabled: Boolean = true, onClick: () -> Unit) {
    Box(
        Modifier
            .size(Rahal.size.iconBox)
            .clip(CircleShape)
            .clickable(enabled = enabled, onClickLabel = label, onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        Icon(
            painter = painterResource(icon),
            contentDescription = label,
            tint = if (enabled) Rahal.colors.brand else Rahal.colors.line,
            modifier = Modifier.size(Rahal.icon.sm),
        )
    }
}

/**
 * **آخرُ سطر السلّة: السعرُ وتحته «− n +» وسلّةُ الحذف** (قرارُ المالك ٢٠٢٦-١٠-٣٠)
 *
 * واحدٌ للصنف وللمشروب — **وبعرضٍ ثابتٍ والسعرُ في آخره بأرقامٍ متساوية العرض**،
 * فتقع الأسعارُ كلُّها في عمودٍ واحدٍ لا تنزاح من سطرٍ لسطر.
 * **ومساحةُ لمسِ الحذف ٤٠** — كانت ٣٠ فتُخطَأ (طلبُ المالك ٢٠٢٦-٠٨-١٨).
 */
@Composable
private fun LineControls(
    qty: Int,
    onLess: () -> Unit,
    onMore: () -> Unit,
    moreEnabled: Boolean = true,
) {
    // **عدّادٌ وحيدٌ بلا سلّةٍ ثانية** (تدقيق D13، ٢٠٢٦-١١-١١) — كانت سلّةُ الحذف تكرّر «−» عند
    // الواحد. **فصار «−» نفسُه سلّةً حمراءَ حين يبقى واحد**، والسعرُ انتقل مع الاسم.
    Row(
        verticalAlignment = Alignment.CenterVertically,
        modifier = Modifier
            .clip(Rahal.shape.pill)
            .border(Rahal.stroke.hair, Rahal.colors.line, Rahal.shape.pill),
    ) {
        if (qty <= 1) {
            Box(
                Modifier
                    .size(Rahal.size.iconBox)
                    .clip(CircleShape)
                    .clickable(onClickLabel = stringResource(R.string.cart_remove), onClick = onLess),
                contentAlignment = Alignment.Center,
            ) {
                Icon(
                    painter = painterResource(com.rahalgo.ui.R.drawable.ic_trash),
                    contentDescription = stringResource(R.string.cart_remove),
                    tint = Rahal.colors.danger,
                    modifier = Modifier.size(Rahal.icon.sm),
                )
            }
        } else {
            QtyButton(R.drawable.ic_minus, stringResource(R.string.cart_qty_less), onClick = onLess)
        }
        Text(
            qty.toString(),
            fontWeight = FontWeight.Bold,
            modifier = Modifier.padding(horizontal = Rahal.space.xs),
        )
        QtyButton(
            com.rahalgo.ui.R.drawable.ic_plus,
            stringResource(R.string.cart_qty_more),
            enabled = moreEnabled,
            onClick = onMore,
        )
    }
}

/** **رأسُ متجرٍ في السلّة** — أيقونةٌ واسمٌ، وبلا اسمٍ (خادمٌ قديم) لا شيء. */
@Composable
private fun CartStoreHeader(name: String) {
    if (name.isBlank()) return
    Row(
        Modifier.fillMaxWidth().padding(top = Rahal.space.sm),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(
            painter = painterResource(com.rahalgo.ui.R.drawable.ic_store),
            contentDescription = null,
            tint = Rahal.colors.brand,
            modifier = Modifier.size(Rahal.icon.sm),
        )
        Spacer(Modifier.size(Rahal.space.sm))
        Text(
            name,
            color = Rahal.colors.ink,
            style = Rahal.type.cardTitle,
            maxLines = 1,
            overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
        )
    }
    RahalDivider()
}

/** **سعرُ السطر بأرقامٍ متساوية العرض** — أكبرُ من اسمه (تدقيق D13). */
@Composable
private fun LinePrice(price: String) {
    Text(
        price,
        color = Rahal.colors.brand,
        fontWeight = FontWeight.Bold,
        style = Rahal.type.cardTitle.copy(fontFeatureSettings = "tnum"),
        maxLines = 1,
    )
}

/** **سقفُ المتاجر نصّاً** — «متجر واحد بس» حين السقفُ واحد. */
@Composable
private fun tooManySourcesText(max: Int): String =
    if (max <= 1) stringResource(R.string.cart_only_one_source)
    else stringResource(R.string.cart_too_many_sources, max.toString())

class CartViewModel(app: Application) : AndroidViewModel(app) {

    companion object {
        /** **سقفُ ملاحظة الطلب للمتجر** (قرارُ المالك ٢٠٢٦-١١-١١). والمحرّكُ يقبل حتّى ٥٠٠. */
        const val NOTES_MAX = 200
    }

    private val api = CustomerApi(AppCore.get().api)
    private val auth = com.rahalgo.shared.auth.AuthApi(AppCore.get().api)

    // ══════════════════════════════════════════════════════════════════
    // **وما كُتب في السلّة يبقى فيها**
    // ══════════════════════════════════════════════════════════════════
    //
    // (قرارُ المالك ٢٠٢٦-٠٨-١٥: «وقت تفوت على سلّتك وتضغط على أيّ
    //  عنصرٍ آخر يبقى بسلّتك ولا يخرج — وقبلُ عانينا من هذا الموضوع
    //  بباقي الأقسام».)
    //
    // **والسلّةُ نفسُها كانت تبقى** — `Cart` شيءٌ عامٌّ في الذاكرة.
    // **وما كُتب فيها لا**: العنوانُ والرمزُ وطريقةُ الدفع كانت
    // `rememberSaveable` **داخل شاشةٍ تُهدَم حين يُضغط تبويبٌ آخر** —
    // **ورمزُ حفظها يُطرح معها.**
    //
    // **فمن كتب عنوانَه ثمّ خرج لينظر في صنفٍ رجع إلى حقلٍ فارغ.**
    //
    // **وموضعُها النموذجُ لا الشاشة** — يعيش ما دام التطبيقُ حيّا.
    var address by mutableStateOf("")
    var promo by mutableStateOf("")

    /** **ملاحظةُ الزبون للمتجر** — تعيش مع النموذج كالعنوان والكود، وتُمحى بعد نجاح الطلب. */
    var notes by mutableStateOf("")

    /**
     * **أثرُ الكود بعد تطبيقه** — وفارغٌ يعني «لم يُطبَّق بعد».
     *
     * (طلبُ المالك ٢٠٢٦-٠٨-١٨.)
     *
     * **ولا يُطبَّق مع كلّ حرفٍ يُكتب** — **ونداءٌ في كلّ ضغطةِ لوحةٍ
     * يُغرق الخادمَ ويومض النتيجةَ**: يكتب أربعةَ أحرفٍ فيرى «غير صالح»
     * أربعَ مرّات قبل أن يُتمّ.
     */
    var promoResult by mutableStateOf<PromoPreview?>(null)
        private set

    var promoBusy by mutableStateOf(false)
        private set

    /**
     * ══════════════════════════════════════════════════════════════════
     * **مفتاحُ المحاولة — يبقى ما دامت لم تنجح**
     * ══════════════════════════════════════════════════════════════════
     *
     * (تدقيقُ الإطلاق ٢٠٢٦-٠٨-١٩ — BUG-001.)
     *
     * **والخطرُ ليس الضغطتين المتتاليتين** — تلك يمنعها `busy`.
     * **الخطرُ أن يُنشأ الطلبُ في الخادم ثمّ تنقطع الشبكةُ قبل الردّ**:
     * يرى «تعذّر» فيضغط ثانيةً — **فطلبان وسائقان وخصمان.**
     *
     * **فيُولَّد مرّةً ويبقى حتّى ينجح** — فإعادةُ المحاولة تحمله نفسَه
     * فيردّ الخادمُ الطلبَ الأوّلَ بعينه (`idempotency.go`).
     *
     * **ويُمحى بعد النجاح** — **ومفتاحٌ يبقى يجعل الطلبَ التالي يردّ
     * جوابَ الذي قبله.**
     */
    // **وصار على القرص لا في هذا النموذج** — انظر `Attempt.kt`:
    // **فمن مات تطبيقُه قبل الجواب كان ينسى مفتاحَه فيُنشئ ثانياً.**


    /** **ويُنسى الأثرُ حين يُبدَّل الكود** — نتيجةُ كودٍ على كودٍ آخرَ كذب. */
    fun typePromo(v: String) {
        promo = v
        promoResult = null
    }

    fun applyPromo() {
        val code = promo.trim()
        if (code.isEmpty() || promoBusy) return
        promoBusy = true
        viewModelScope.launch {
            runCatching {
                // **وما كان معروضاً من خصمٍ يُقارَن به** (`PR`).
                //
                // **والخصمُ على مجموع المحرّك لا على مجموع السلّة المخزَّن**
                // — `CUST-DEF-005`: **المحرّكُ يحسب الخصمَ على `subtotal`
                // الحاليّ عند الإنشاء** (`validatePromo`)، **فلو حُسبت المعاينةُ
                // على `Cart.subtotal` القديم لَعُرض خصمٌ ويُحاسَب بغيره.**
                api.previewPromo(
                    code, priced?.subtotal ?: Cart.subtotal, priced?.deliveryFee ?: 0,
                    expectedDiscount = promoResult?.discount,
                )
            }.onSuccess {
                promoResult = it
                // **وسقوطُ الخصم تبدّلٌ كغيره** — **يُعرَض في القائمة
                // نفسِها ويوجب المراجعةَ نفسَها.**
                if (it.changes.isNotEmpty()) {
                    changes = changes.filter { c ->
                        c.type != com.rahalgo.ui.CartChanges.PROMO_CHANGED
                    } + it.changes
                }
            }
                .onFailure { Flash.fail(apiError(getApplication(), it as Exception)) }
            promoBusy = false
        }
    }
    /** **شو بيندفع من المحفظة** (قرارُ المالك ٢٠٢٦-١١-٢٠): `none` كاش · `delivery` التوصيل · `full` الكل. */
    var walletScope by mutableStateOf("none")

    /** **يدفع عند الباب بشام كاش** (مع `none` وحدَه) — يُرسَل `pay_shamcash` للمحرّك. */
    var payShamcash by mutableStateOf(false)
    /** **إكرامية الكابتن** — من المحفظة وحدَها؛ 0 = لا شكراً، وتُصفَّر عند الرجوع للنقد. */
    var tip by mutableStateOf(0L)

    var priced by mutableStateOf<Quote?>(null)
        private set

    // ══════════════════════════════════════════════════════════════════
    // **الموافقةُ على حالٍ بعينها** (`CA`، ٢٠٢٦-٠٩-١٥)
    // ══════════════════════════════════════════════════════════════════
    //
    // **ومن وافق على مجموعٍ ثمّ تبدّل قبل أن يضغط لم يوافق على
    // الجديد** — **والبوّابةُ في `ui` تقرؤها السلّةُ والدفع.**
    private val gate = com.rahalgo.ui.ReviewGate()

    /** **ما تبدّل منذ أن رآه** — من المحرّك، ومن معاينة الكود. */
    var changes by mutableStateOf<List<com.rahalgo.shared.model.CartChange>>(emptyList())
        private set

    /** **بصمةُ الحال المعروضة الآن** — تتبدّل بتبدّل أيّ رقمٍ يراه. */
    val fingerprint: String
        get() = com.rahalgo.ui.CartChanges.fingerprint(
            subtotal = priced?.subtotal ?: Cart.subtotal,
            deliveryFee = priced?.deliveryFee ?: 0,
            total = priced?.total ?: 0,
            discount = promoResult?.discount ?: 0,
            lines = Cart.lines.map { it.key to it.qty },
            point = lastPoint,
            available = priced?.availability?.available ?: true,
        )

    private var lastPoint: String = ""

    /** **أيُسمَح بالإرسال الآن؟** — **ولا تبدّلَ ⇒ نعم بلا مراجعة.** */
    val canSubmit: Boolean get() = gate.canSubmit(changes, fingerprint)

    /** **يوافق على ما بين يديه الآن** — **لا على ما يأتي.** */
    fun acceptChanges() {
        gate.accept(fingerprint)
    }

    var busy by mutableStateOf(false)
        private set

    var error by mutableStateOf("")
        private set

    /**
     * **رمزُ آخرِ خطأٍ من المحرّك** — لتمييز سقف الدفع نقداً (`cod_limit_exceeded`)
     * فيُتبَع ببابِ واتساب، دون أن يُغيَّر نصُّ الرسالة.
     */
    var errorCode by mutableStateOf("")
        private set

    /**
     * **رقمُ واتساب المركزيُّ للدعم** — من المنصّة لا مكتوبٌ هنا (`ContactPage`
     * تقرؤه كذلك). يُجلب عند سقف النقد وحدَه فلا يُثقَل كلُّ فتحِ سلّة.
     */
    var supportWhatsapp by mutableStateOf("")
        private set

    /**
     * **أُرسل ولا نعلم أوصل؟** (`SR-07`)
     *
     * **وتقرؤها الشاشةُ فتقول «تحقّق من طلباتك»** — **لا «فشل
     * الإرسال»**: **ومن قيل له فشل وهو لم يفشل يعيد الكرّة.**
     */
    var uncertain by mutableStateOf(false)
        private set

    /**
     * ══════════════════════════════════════════════════════════════════
     * **«يُطلب معه» — مشروبٌ ومقبّلاتٌ وحلوى**
     * ══════════════════════════════════════════════════════════════════
     *
     * (طلبُ المالك ٢٠٢٦-٠٨-٢٢: «حركةٌ ذكيّةٌ بالأكل تعرض عليه كولا أو
     *  عيران، هي أكثرُ شيءٍ تنطلب».)
     *
     * **وصنفٌ مستقلٌّ لا خيارٌ ملصوق**: من طلب ثلاثةَ ساندويشات وكولتين
     * **لا يستطيع قولَها بالخيارات** — إمّا كولا لكلٍّ أو لا شيء.
     */
    var suggested by mutableStateOf<List<Item>>(emptyList())
        private set

    /**
     * **تُنادى متى تبدّلت السلّة** — **وما فيها يُستثنى**: اقتراحُ ما
     * اشتراه يقول له إنّا لا نقرأ سلّته.
     *
     * **وإخفاقُها لا يُقال ولا يُسجَّل خطأً في الشاشة** — **هي زيادةٌ
     * لا ركن**، ورسالةُ عطبٍ لأجل اقتراحٍ تُقلق بلا سبب.
     */
    fun loadSuggestions() {
        // **مطفأةٌ بقرار المالك** (٢٠٢٦-١٠-١٤) — لا نداءَ لاقتراحٍ لا يُعرض.
        suggested = emptyList()
    }

    // ══════════════════════════════════════════════════════════════════
    // **نيّةُ التوسّع — حالُ الزرّ وحدَها هنا** (`CR`، ٢٠٢٦-٠٩-١٤)
    // ══════════════════════════════════════════════════════════════════
    //
    // **ومتى يُعرَض الزرُّ تقرّره `ServiceReason`** — **ولو قرّرته
    // الشاشةُ لَعرضته يوماً لسببٍ زمنيّ.**

    /** **جارٍ التسجيل.** */
    var demandBusy by mutableStateOf(false)
        private set

    /** **سُجّل** — فيُبدَّل الزرُّ بنصِّ ما بعد التسجيل. */
    var demandDone by mutableStateOf(false)
        private set

    /**
     * sendDemand **يسجّل النيّةَ التي يقرّرها الخادم.**
     *
     * **وسقوطُ النداء يُقال** — **وزرٌّ يُضغط ولا يقع شيءٌ يُقرأ عطباً.**
     *
     * **و«صارت متاحة» ليست عطباً** — **بل خبرٌ سارّ**: يُحدَّث التسعير.
     */
    fun sendDemand(reason: String, address: String, lat: Double, lng: Double) {
        if (demandBusy || demandDone) return
        val kind = com.rahalgo.ui.ServiceReason.ctaKind(reason)
        if (kind.isEmpty()) return
        demandBusy = true
        viewModelScope.launch {
            runCatching { api.demand(lat, lng, kind, address) }
                .onSuccess { demandDone = true; error = "" }
                .onFailure {
                    error = apiError(getApplication(), it as Exception)
                    quote(lat, lng)
                }
            demandBusy = false
        }
    }

    fun locate() = Here.refresh(getApplication())

    /**
     * **يُجدّد حالَ الاستقبال إن شاخت.**
     *
     * **ولا يُنادى الخادمُ في كلّ فتحةٍ** — **حالٌ عمرُها ثوانٍ لا
     * تحتاج نداءً**، **وشبكةٌ ضعيفةٌ تُثقَل بما لا يفيد.**
     *
     * **وسقوطُ النداء لا يُعطّل شيئاً** — **والحالُ القديمةُ أصدقُ من
     * لا حال، والمحرّكُ يردّ الطلبَ إن كان مغلقاً.**
     */
    fun refreshServing() {
        val now = android.os.SystemClock.elapsedRealtime()
        if (!Serving.stale(now)) return
        viewModelScope.launch {
            runCatching { auth.platform() }
                .onSuccess { Serving.put(it.ordering, android.os.SystemClock.elapsedRealtime()) }
        }
    }

    fun quote(lat: Double?, lng: Double?) {
        if (lat == null || lng == null || Cart.lines.isEmpty()) {
            priced = null
            return
        }
        // **وما كان معروضاً يُرسَل ليُقارَن** — **ولا يُصدَّق منه
        // حكمٌ**: **الحقيقةُ من المحرّك.**
        //
        // **وحتّى أوّلُ تسعيرةٍ تُقارَن** — `CUST-DEF-005`: أسعارُ الأسطر
        // المحفوظةُ هي ما رآه الزبون (مجموعُ السلّة منها)، **فسعرٌ تبدّل عن
        // وقت الإضافة يُبرَز عند أوّل فتحةٍ ويدخل بوّابةَ المراجعة**، ولا يمرّ
        // بلا مقارنةٍ فيُحاسَب بغير ما رأى. **ولا تُخترَع أجرةُ توصيلٍ لم
        // تُعرَض** — تُقارَن الأجرةُ فقط بعد أن يردَّها المحرّكُ مرّة.
        val seen = priced
        val expected: Map<String, Any> = buildMap {
            put("lines", Cart.lines.associate { it.item.id to it.unitPrice })
            if (seen != null) put("delivery_fee", seen.deliveryFee)
        }
        val point = "$lat,$lng"
        lastPoint = point
        viewModelScope.launch {
            runCatching {
                api.quote(Cart.lines.map { it.toPayload() }, lat, lng, expected)
            }.onSuccess {
                // ══════════════════════════════════════════════════════
                // **وتسعيرةُ عنوانٍ غادره لا تُكتب فوق عنوانِه** (`AB-03`)
                // ══════════════════════════════════════════════════════
                //
                // **ونداءان يتسابقان يصل أبطؤهما آخراً**: **يختار
                // الرقّة فدمشق، فتصل تسعيرةُ الرقّة بعدها** — **فيقرأ
                // أجرةَ مدينةٍ وعنوانُه في أخرى.**
                //
                // **والمحرّكُ يحمي المال** (يُعاد الحسابُ عند الإرسال) —
                // **وهذا يحمي ما يُقرأ**: **ورقمٌ يُعرَض ولا يصمد وعدٌ
                // لا يُوفى.**
                //
                // **وحالُ التوفّر محميّةٌ بمفتاح النقطة أصلاً**
                // (`Orderable.put`) — **وهذه كانت الباب المتروك.**
                if (lastPoint != point) return@onSuccess
                priced = it
                changes = it.changes
                error = ""
                errorCode = ""
                // **ومُوقِّتُ الحدِّ يُعاد تسليحُه على حدِّ منطقةِ السلّة** (Batch 5)
                // — من التسعيرة نفسِها، فتنقلب السلّةُ عند الإغلاقِ القادمِ بلا لمس.
                com.rahalgo.customer.BoundaryScheduler.syncZone(it.availability)
                // **وكودُ الخصم يُعاد تقييمُه على المجموع الجديد** —
                // `CUST-DEF-005`: تبدّل المجموعُ (سعرٌ أو كمّيّة) فخصمُ الأمس
                // على مجموع الأمس. **فيُعاد التقييمُ على الحاليّ**، ويُبرِز
                // `PromoChange` أيَّ فرقٍ فيدخل بوّابةَ المراجعة — **فلا يُعرَض
                // خصمٌ بائتٌ ولا يُحاسَب بغيرِ ما رُئي.**
                if (promoResult != null) applyPromo()
            }.onFailure {
                // **وعطبُ نداءٍ لعنوانٍ غادره لا يُعرَض على عنوانِه.**
                if (lastPoint != point) return@onFailure
                error = apiError(getApplication(), it as Exception)
                // **والتسعيرةُ لا تُنشئ طلباً** فلا سقفَ نقدٍ منها — يُصفَّر الرمز.
                errorCode = ""
            }
        }
    }

    fun send(
        address: String,
        lat: Double,
        lng: Double,
        payment: String,
        promo: String,
        onDone: () -> Unit,
        elsewhere: Boolean = false,
    ) {
        if (busy) return
        busy = true
        error = ""
        errorCode = ""
        // **ولا يُرسَل كودٌ لم يُطبَّق ويُعرَض أثرُه** — `CUST-DEF-005`:
        // **`typePromo` يمحو النتيجةَ عند كلّ تعديل**، فوجودُ نتيجةٍ سارية
        // يعني أنّ هذا النصَّ بعينِه طُبِّق وعُرض خصمُه. **وكودٌ مكتوبٌ بلا
        // تطبيقٍ يُطبّقه الخادمُ فيُحاسَب بخصمٍ لم يُعرَض** — فلا يُمرَّر إلّا
        // المطبَّقُ الساري.
        val code = if (promoResult?.valid == true) promo.trim() else ""
        // **ولا يُولَّد إن كان قائماً** — محاولةٌ ثانيةٌ لطلبٍ واحد.
        //
        // **وعلى القرص** — **فمن مات تطبيقُه قبل الجواب يحمل مفتاحَه
        // نفسَه فيردّ المحرّكُ طلبَه الأوّل** (`Attempt`).
        val key = com.rahalgo.ui.Attempt.key(com.rahalgo.ui.Attempt.ORDER)
        viewModelScope.launch {
            try {
                val ref = api.createOrder(
                    NewOrder(
                        items = Cart.lines.map { it.toPayload() },
                        addressText = address,
                        lat = lat,
                        lng = lng,
                        paymentMethod = payment,
                        walletScope = walletScope,
                        promoCode = code,
                        notes = notes.trim(),
                        payShamcash = if (payShamcash && walletScope != "full") true else null,
                        tip = tip.takeIf { it > 0 && walletScope != "none" && !payShamcash },
                    ),
                    attemptKey = key,
                )
                // **والمفتاحُ يُمحى بعد النجاح** — انظر `Attempt`.
                com.rahalgo.ui.Attempt.clear(com.rahalgo.ui.Attempt.ORDER)
                uncertain = false
                if (elsewhere && ref.id.isNotEmpty()) markElsewhere(ref.id)
                // **والسلّةُ تُفرَغ بعد أن يُقيَّد الطلبُ لا قبله** —
                // **ومن فرّغها قبل الجواب خسر سلّةَ من سقط نداؤه.**
                Cart.clear()
                notes = ""
                onDone()
            } catch (e: Exception) {
                // ══════════════════════════════════════════════════════
                // **ولا يُقال «فشل» لما لا يُدرى** (`SR-07`)
                // ══════════════════════════════════════════════════════
                //
                // **وردُّ المحرّك حسمٌ**: وصل النداءُ وأجاب — **فيُمحى
                // المفتاحُ وتبقى السلّةُ ليصحّح ما رُدّ لأجله.**
                //
                // **وانقطاعُ الشبكة ليس حسماً** — **قد يكون الطلبُ
                // قُيِّد وضاع الجواب.** **فيُقال «لا ندري» ويبقى
                // المفتاحُ**: **إعادةُ الضغط تردّ الطلبَ الأوّلَ بعينه.**
                if (com.rahalgo.ui.isDecided(e)) {
                    com.rahalgo.ui.Attempt.clear(com.rahalgo.ui.Attempt.ORDER)
                    uncertain = false
                } else {
                    uncertain = true
                }
                error = apiError(getApplication(), e)
                errorCode = (e as? com.rahalgo.shared.net.ApiClient.ApiException)?.body?.code ?: ""
                // **وسقفُ الدفع نقداً يفتح بابَ الدعم** — الرقمُ المركزيُّ من
                // المنصّة، يُجلب عند الحاجة وحدَها (لا مع كلّ إرسال).
                if (errorCode == "cod_limit_exceeded" && supportWhatsapp.isEmpty()) {
                    runCatching { auth.platform() }
                        // **ورقمٌ واحدٌ للحساب وعليه واتساب** (قرارُ المالك) — فإن لم يُضبط
                        // واتسابٌ منفصلٌ فرقمُ الدعم، **كما تفعل صفحةُ التواصل** (تدقيقُ ٢٠٢٦-١٠-٢٧).
                        .onSuccess { supportWhatsapp = it.social.whatsapp.ifBlank { it.supportPhone } }
                }
            }
            busy = false
        }
    }

    /**
     * **«لا، لشخص تاني»** (قرارُ المالك ٢٠٢٦-١١-٢٤) — **ما تبدأ المشاركةُ لهالطلب** (`LiveStopped`)
     * ويُقال للمحرّك فيرفض أيَّ نقطة ويشوف الكابتنُ «الطلب لشخص تاني». **ومحاولتان**: شبكةٌ سقطت
     * مرّةً لا تقود الكابتنَ إلى موقع زبونٍ قال إنّه مو هناك.
     */
    private fun markElsewhere(orderId: String) {
        val app = getApplication<Application>()
        com.rahalgo.customer.live.LiveStopped.add(app, orderId)
        if (com.rahalgo.customer.live.LiveShare.activeOrderId == orderId) {
            com.rahalgo.customer.live.LiveShare.stop(app)
        }
        viewModelScope.launch {
            repeat(2) {
                try {
                    api.setElsewhere(orderId, true)
                    return@launch
                } catch (e: kotlinx.coroutines.CancellationException) {
                    throw e
                } catch (_: Exception) {
                    kotlinx.coroutines.delay(3000)
                }
            }
        }
    }

    /**
     * ══════════════════════════════════════════════════════════════════
     * **إقرارٌ صريحٌ يُنهي «لا ندري» — لا تعديلٌ صامت** (`CAF-02`)
     * ══════════════════════════════════════════════════════════════════
     *
     * **ومحاولةٌ لم تُحسَم لا تُطرَح بتعديل السلّة**: **من عدّل ثمّ أرسل
     * بالمفتاح نفسِه يُرَدّ `409 idempotency_key_reused`** — **فلا طلبٌ
     * ثانٍ فوق سابقٍ قد نجح.**
     *
     * **والخروجُ منها هنا وحدَه**: يتحقّق صاحبُها من «طلباتي» (يقول له ذلك
     * تحذيرُ `PC-8`)، **فإن لم يجد طلبَه أقرّ ببدء محاولةٍ جديدة** —
     * **فيُمحى المفتاحُ القديمُ عن قصدٍ لا صمتاً**، ويُولَّد التالي طازجاً.
     */
    fun acknowledgeUncertain() {
        com.rahalgo.ui.Attempt.clear(com.rahalgo.ui.Attempt.ORDER)
        uncertain = false
        error = ""
    }
}

/**
 * **خيارُ دفعٍ — دائرةٌ ونصٌّ في إطار.**
 *
 * (طلبُ المالك ٢٠٢٦-٠٨-١٨: «اجعلها واضحةً أنّها أزرارُ اختيار».)
 *
 * **والدائرةُ هي التي تقول «اختر واحدا»** — إطارٌ ملوّنٌ وحدَه يُقرأ
 * زرَّ فعلٍ فيُضغط ظنّاً أنّه يدفع.
 *
 * **وكلاهما بعرضٍ واحد** — **وخيارٌ أعرضُ من أخيه يُقرأ الموصى به.**
 */
@Composable
internal fun PayChoice(
    text: String,
    on: Boolean,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    onPick: () -> Unit,
) {
    // **والخيارُ المعطّلُ رماديٌّ لا يُضغط** (`CUST-WAL-011`): الرصيدُ لا
    // يكفي فلا يُختار المحفظةُ أصلاً — لا يُردّ بعد الضغط.
    val tint = if (on && enabled) Rahal.colors.brand else Rahal.colors.line
    Row(
        modifier
            .clip(Rahal.shape.md)
            .border(if (on && enabled) Rahal.stroke.focus else Rahal.stroke.hair, tint, Rahal.shape.md)
            .background(
                if (on && enabled) Rahal.colors.brand.copy(alpha = 0.06f) else Color.Transparent,
            )
            .then(if (enabled) Modifier.clickable(onClick = onPick) else Modifier)
            .padding(horizontal = Rahal.space.md, vertical = Rahal.space.md),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        RadioButton(selected = on && enabled, onClick = onPick, enabled = enabled)
        Text(
            text = text,
            color = if (enabled) Rahal.colors.ink else Rahal.colors.inkMuted,
            style = Rahal.type.body,
            fontWeight = if (on && enabled) FontWeight.Bold else FontWeight.Normal,
        )
    }
}

/**
 * servingText **سببُ إغلاق الاستقبال نصّاً — ومتى نعود إن عُرف.**
 *
 * **ونصُّ المالك أوّلاً** — **فهو يعرف سببَه، ونصُّ الحزمة عامٌّ.**
 */
internal fun servingText(ctx: android.content.Context): String {
    val own = Serving.message.trim()
    val base = if (own.isNotEmpty()) own else ctx.getString(
        if (Serving.reason == "temporarily_unavailable") {
            R.string.err_temporarily_unavailable
        } else {
            R.string.err_platform_closed_now
        },
    )
    val back = com.rahalgo.ui.backAtText(Serving.nextAt)
    return if (back == null) base else ctx.getString(R.string.err_back_at, base, back)
}

/**
 * zoneClosedText **سببُ توقّف التوصيل إلى المنطقة — ومتى يعود إن عُرف.**
 *
 * **ولا يُخترَع موعد** — **وخادمٌ لا يعرف متى يعود لا يُنطَق عنه.**
 */
private fun zoneClosedText(
    ctx: android.content.Context,
    q: com.rahalgo.shared.model.Quote?,
): String {
    val base = ctx.getString(R.string.err_zone_closed_now)
    val back = com.rahalgo.ui.backAtText(q?.nextAvailableAt)
    return if (back == null) base else ctx.getString(R.string.err_back_at, base, back)
}
