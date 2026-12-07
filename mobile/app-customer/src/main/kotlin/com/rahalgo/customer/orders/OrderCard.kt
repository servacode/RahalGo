package com.rahalgo.customer.orders

import com.rahalgo.ui.RahalDivider

import androidx.compose.foundation.clickable
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.selection.selectable
import androidx.compose.ui.draw.rotate
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.ui.text.style.TextOverflow
import com.rahalgo.ui.ConfirmDialog
import com.rahalgo.ui.RahalTextButton
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.size
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import com.rahalgo.ui.Since
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.rahalgo.customer.R
import androidx.compose.foundation.background
import androidx.compose.ui.draw.clip
import androidx.compose.foundation.layout.padding
import com.rahalgo.design.Rahal
import com.rahalgo.shared.customer.MyOrder
import com.rahalgo.shared.customer.MyOrderLine
import com.rahalgo.shared.customer.effectiveWalletScope
import androidx.compose.foundation.layout.width
import com.rahalgo.ui.Chip
import com.rahalgo.ui.KeyValue
import com.rahalgo.ui.Stages
import com.rahalgo.ui.money
import com.rahalgo.ui.amountText
import com.rahalgo.ui.RahalButton
import com.rahalgo.ui.Tone
import com.rahalgo.ui.RahalOutlineButton

/**
 * ══════════════════════════════════════════════════════════════════════
 * **بطاقةُ طلبٍ — كلُّ شيءٍ فيها ولا صفحةَ ثانية**
 * ══════════════════════════════════════════════════════════════════════
 *
 * (قرارُ المالك في الويب ٢٠٢٦-٠٨-١٠: «الفاتورة تصير بنفس الكرت، بالكرت
 *  كلُّ صنفٍ وسعره في حقلٍ خاصٍّ مرتّب».)
 *
 * **وصفحةٌ ثانيةٌ لكلّ طلبٍ تعني خروجاً وعودة** — ومن يتابع طلبَه يفتح
 * الشاشةَ عشرَ مرّاتٍ في نصف ساعة.
 */
@Composable
fun OrderCard(
    order: MyOrder,
    onCancel: (() -> Unit)?,
    onComplain: (() -> Unit)?,
    onRate: (() -> Unit)?,
    /**
     * **حديثُ الطلب مع السائق** — وفارغُه لا سائقَ بعد.
     *
     * (شكوى المالك ٢٠٢٦-٠٨-١٨: «أيقونةُ الدردشة لم تظهر عند الزبون،
     *  تأكّد منها أنّ السائق والزبون يستطيعون التحدّث فيها».)
     *
     * **والمحرّكُ يسمح للطرفين منذ بُني** (`/orders/{id}/messages`)
     * — **والزبونُ لم يكن له بابٌ إليه**: «دردشاتي السابقة» في القائمة
     * **تُبنى من الرسائل**، فلا تعرض طلباً لم يُكتب فيه شيءٌ بعد.
     *
     * **فمن أراد أن يبدأ لا يجد من أين** — والسائقُ عنده الحديثُ داخل
     * شاشة رحلته.
     */
    onChat: (() -> Unit)? = null,
    /**
     * **رصيدُ المحفظة** — لبوّابة أهليّة الدفع من المحفظة في تأكيد عرض
     * الطلب المخصَّص (Batch 2c). **يُمرَّر من `ShellViewModel`.**
     */
    walletBalance: Long = 0,
    /** **يؤكّد عرضَ الطلب المخصَّص بالطريقة المختارة** — و`null` لا تأكيدَ هنا. */
    onConfirmQuote: ((String, Long) -> Unit)? = null,
    /** **جارٍ تأكيدُ عرضٍ الآن** — يُعطّل الزرَّ ويُظهر دوّارة. */
    confirming: Boolean = false,
    /** **يرفض السعرَ الجديد** بعد الاستلام — و`null` لا رفضَ هنا. */
    onRejectQuote: (() -> Unit)? = null,
    /**
     * **مهلةُ الإلغاء جنب الحال في رأس البطاقة** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — «يمكنك إلغاء
     * الطلب خلال 46 ثانية»، والزرُّ تحت بلا عدّاد. و`null` بلا مهلةٍ تُعرض.
     */
    cancelHint: String? = null,
    /**
     * **يبدّل شو بيندفع من المحفظة** (قرارُ المالك ٢٠٢٦-١١-٠٩) — `none` · `full` · `delivery`، لحد ما
     * يوصل الكابتن للباب. و`null` لا تبديلَ هنا (السجلّ).
     */
    onChangeWalletScope: ((String, Boolean?, Long?) -> Unit)? = null,
    /** **«اطلب مرة تانية»** (قرارُ المالك ٢٠٢٦-١١-١١) — للمُسلَّم العاديّ وحدَه، و`null` لا زرّ. */
    onReorder: (() -> Unit)? = null,
    /** **«امسح من السجل»** (قرارُ المالك ٢٠٢٦-١٢-٠٧) — للمنتهي وحدَه، و`null` لا زرّ. */
    onHide: (() -> Unit)? = null,
) {
    // ══════════════════════════════════════════════════════════════════
    // **المنتهي بطاقةٌ مطويّةٌ تُفتح بلمسة** (قرارُ المالك ٢٠٢٦-١١-١١، تدقيق D3)
    // ══════════════════════════════════════════════════════════════════
    //
    // **كانت كلُّ بطاقةٍ طويلةً حتّى بعد التسليم، وشريطُ المراحل السداسيُّ يظهر على
    // طلبٍ انتهى** — فتضيع الطلباتُ الجارية بين القديمة. **فالمنتهي (مُسلَّمٌ أو
    // ملغى…) سطرٌ واحدٌ: المتجرُ والحالُ والإجماليُّ والتاريخ**، ويُفتح بلمسةٍ ليُري
    // الفاتورةَ كاملةً. **ولا شريطَ مراحلَ له أبداً.** والجاري مفتوحٌ كما كان.
    val finished = ended(order.status)
    var expanded by rememberSaveable(order.id) { mutableStateOf(!finished) }
    val collapsed = finished && !expanded
    com.rahalgo.ui.RahalCard {
        // **اسمُ المتجر عنوانُ البطاقة ورقمُ الطلب بجانبه مقروءاً** (تدقيق D3) — كان الرقمُ
        // رماديّاً صغيراً وكان العنوانُ غائباً، **والزبونُ يعرف «من أين» قبل «كم رقمُه».**
        Row(
            Modifier
                .fillMaxWidth()
                .then(if (finished) Modifier.clickable { expanded = !expanded } else Modifier),
            horizontalArrangement = Arrangement.spacedBy(Rahal.space.sm),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                text = orderTitle(order),
                color = Rahal.colors.ink,
                style = Rahal.type.cardTitle,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f),
            )
            Text(
                // **ورقمُه كما يعرفه الجميع** — لا ستّةُ أحرفٍ من
                // معرّفه: **رقمٌ لا يعرفه صاحبُه ولا المكتبُ لا يُستعمل
                // في شكوى.**
                text = "#" + order.number,
                color = Rahal.colors.inkMuted,
                style = Rahal.type.label,
                maxLines = 1,
            )
            if (finished) {
                androidx.compose.material3.Icon(
                    painter = androidx.compose.ui.res.painterResource(com.rahalgo.ui.R.drawable.ic_chevron_down),
                    contentDescription = null,
                    tint = Rahal.colors.inkMuted,
                    modifier = Modifier
                        .size(Rahal.icon.sm)
                        .rotate(if (expanded) 180f else 0f),
                )
            }
        }
        Spacer(Modifier.height(Rahal.space.sm))
        Row(
            Modifier
                .fillMaxWidth()
                .then(if (finished) Modifier.clickable { expanded = !expanded } else Modifier),
            horizontalArrangement = Arrangement.spacedBy(Rahal.space.sm),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            // **رقاقةُ الحال الموحّدة** — بالنبرات الخمس نفسِها في التطبيقات كلِّها.
            com.rahalgo.ui.StatusChip(statusText(order.status), statusTone(order.status))
            if (onCancel != null && cancelHint != null) {
                Text(
                    text = cancelHint,
                    color = Rahal.colors.danger,
                    style = Rahal.type.label,
                    modifier = Modifier.weight(1f),
                )
            }
        }

        // **المطويُّ: الإجماليُّ والتاريخُ سطرٌ ثمّ تنتهي البطاقة** — والتقييمُ يبقى بزرّه
        // (زرٌّ واحدٌ لا يُطوِّل البطاقة) كي لا يُدفن وراء لمسة.
        if (collapsed) {
            val ctx0 = LocalContext.current
            val now0 by com.rahalgo.ui.rememberNow()
            Spacer(Modifier.height(Rahal.space.sm))
            Row(
                Modifier
                    .fillMaxWidth()
                    .clickable { expanded = true },
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    text = money(order.total),
                    color = Rahal.colors.brand,
                    fontWeight = FontWeight.Bold,
                    style = Rahal.type.cardTitle,
                )
                Since.text(ctx0, order.createdAt, now0).takeIf { it.isNotEmpty() }?.let {
                    Text(
                        text = it,
                        color = Rahal.colors.inkMuted,
                        style = Rahal.type.caption,
                    )
                }
            }
            onRate?.let {
                Spacer(Modifier.height(Rahal.space.md))
                RahalButton(onClick = it, modifier = Modifier.fillMaxWidth()) {
                    Text(stringResource(R.string.ord_rate))
                }
            }
            onReorder?.let {
                Spacer(Modifier.height(Rahal.space.sm))
                com.rahalgo.ui.RahalOutlineButton(onClick = it, modifier = Modifier.fillMaxWidth()) {
                    Text(stringResource(R.string.ord_reorder))
                }
            }
            onHide?.let {
                com.rahalgo.ui.RahalTextButton(onClick = it, tone = com.rahalgo.ui.Tone.Danger) {
                    Text(stringResource(R.string.ord_hide_one))
                }
            }
            return@RahalCard
        }

        // **وما ليس في المنصّة يُقال بلفظ صاحبه** — لا «طلب #12».
        if (order.kind == "custom" && order.customRequest.isNotEmpty()) {
            Spacer(Modifier.height(Rahal.space.sm))
            Text(
                text = stringResource(R.string.ord_wanted) + " " + order.customRequest,
                color = Rahal.colors.ink,
                style = Rahal.type.body,
            )
        }
        // **وصورُ قائمته أو الغرض** (قرارُ المالك ٢٠٢٦-١١-١١) — تحت وصف ما يريده.
        if (order.kind == "custom" && order.customPhotos.isNotEmpty()) {
            Spacer(Modifier.height(Rahal.space.sm))
            val ctx = androidx.compose.ui.platform.LocalContext.current
            com.rahalgo.ui.CustomPhotoStrip(
                urls = order.customPhotos,
                media = { p -> com.rahalgo.customer.Backend.of(ctx).media(p) },
            )
        }

        // ══════════════════════════════════════════════════════════════
        // **وشريطُ المراحل يأتي من المحرّك كاملا**
        // ══════════════════════════════════════════════════════════════
        //
        // **والخاصُّ لا متجرَ له** — فلا «قيد التحضير»: يُقبل ثمّ
        // يُسنَد لسائقٍ ثمّ **يشتريه** ثمّ يمشي ثمّ يصل ثمّ يُسلّم.
        // **والمحرّكُ يعرف الفرقَ ويرسل مسارَ كلٍّ منهما.**
        //
        // **و`stage_at = -1` تعني انتهى قبل أن يصل** — وشريطٌ يقف في
        // منتصفه يُقرأ «عالق» لا «انتهى».
        if (!finished && order.stageAt >= 0 && order.stages.isNotEmpty()) {
            Spacer(Modifier.height(Rahal.space.md))
            // **ودرّاجتُه تمشي ما دام جاريا** — والمنتهي لا شريطَ له.
            Stages(order.stages.map { stageLabel(it, order.customMode == "amanah") }, order.stageAt, live = true)
        }

        // ══════════════════════════════════════════════════════════════
        // **وكم يأخذ تقريباً — من المحرّك** (تدقيقُ ٢٠٢٦-١٠-٢٧)
        // ══════════════════════════════════════════════════════════════
        //
        // **أكثرُ سؤالٍ عند الزبون «إيمتى بيوصل؟»** والمحرّكُ يرسل التقدير. **وبالطريق
        // زمنُ الطريق من المتجر إلى بابه** (`to_door_eta_sec`، يُلتقط عند الاستلام)،
        // **وقبله مدّةُ التوصيل المتوقّعة** (`delivery_estimate_min`). **ولا يُخترَع رقم.**
        if (!ended(order.status)) {
            val door = order.toDoorEtaSec?.takeIf {
                it > 0 && order.status in setOf("picked_up", "on_the_way")
            }
            val etaText = when {
                // **وما لا متجرَ له (أمانة/مشترى حرّ) لا «من المتجر»** (٢٠٢٦-١١-٠٤).
                door != null -> stringResource(
                    if (order.kind == "custom") R.string.ord_eta_door_nostore
                    else R.string.ord_eta_door,
                    com.rahalgo.ui.minutes(((door + 59) / 60).toLong()),
                )
                order.deliveryEstimateMin > 0 && order.status != "at_dropoff" -> stringResource(
                    R.string.ord_eta_estimate,
                    com.rahalgo.ui.minutes(order.deliveryEstimateMin.toLong()),
                )
                else -> ""
            }
            if (etaText.isNotEmpty()) {
                Spacer(Modifier.height(Rahal.space.sm))
                Text(
                    text = etaText,
                    color = Rahal.colors.brand,
                    fontWeight = FontWeight.Bold,
                    style = Rahal.type.caption,
                )
            }
        }

        // **والسائقُ يُسمّى حين يُسنَد** — ومن يعرف اسمَ من يحمل طلبَه
        // يطمئنّ.
        // **والسائقُ يُسمّى حين يُسنَد** — **ويصل `null` قبل ذلك.**
        order.driverName?.takeIf { it.isNotEmpty() && !ended(order.status) }?.let {
            Spacer(Modifier.height(Rahal.space.md))
            KeyValue(stringResource(R.string.ord_driver), it)
        }

        // ══════════════════════════════════════════════════════════════
        // **وموقعُه يُشارَك الآن؟ فالإيقافُ هنا أيضاً** (قرارُ المالك ٢٠٢٦-١٠-١٦)
        // ══════════════════════════════════════════════════════════════
        //
        // **لا في الإشعار وحدَه** — من فتح «طلباتي» يرى أنّ موقعَه يُرسَل ويوقفه بضغطة.
        if (com.rahalgo.customer.live.LiveShare.activeOrderId == order.id) {
            Spacer(Modifier.height(Rahal.space.md))
            Row(
                Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    text = stringResource(R.string.live_card_sharing),
                    color = Rahal.colors.success,
                    style = Rahal.type.caption,
                    fontWeight = FontWeight.Bold,
                    modifier = Modifier.weight(1f),
                )
                // **ولا «أوقف المشاركة» هنا** (قرارُ المالك ٢٠٢٦-١١-٢٤) — يُوقفها بالغلط من لا يعرفها؛
                // **والإيقافُ من «حسابي ← الإعدادات»** وحدَه.
            }
        }

        // ══════════════════════════════════════════════════════════════
        // **وما فيه باختصارٍ كما يرسله المحرّك**
        // ══════════════════════════════════════════════════════════════
        //
        // **والقائمةُ لا تحمل الأصنافَ صنفاً صنفا** — تحمل عدَّها
        // ومختصرَها (`items_count` و`items_preview`). **وتفصيلُها في
        // صفحة الطلب.**
        //
        // **ونداءٌ لكلّ بطاقةٍ ليُعرض تفصيلُها** يعني عشرةَ نداءاتٍ في
        // شاشةٍ واحدة.
        // **وطلبٌ من محلّين فأكثر: أقسامُه وحالُ كلٍّ منها** — وغيابُ الحقل لا يرسم شيئاً.
        OrderSectionsBlock(order.sections)

        val lines = order.items.orEmpty()
        val invoice =order.kind != "custom" && lines.isNotEmpty()
        if (invoice) {
            // **فاتورةٌ جدولٌ كاملٌ لا «شاورما دجاج، شاورما دجاج»** (قرارُ المالك ٢٠٢٦-١٠-٣٠) —
            // بنودُها ومجاميعُها في الأعمدة نفسِها.
            Spacer(Modifier.height(Rahal.space.md))
            RahalDivider()
            Spacer(Modifier.height(Rahal.space.sm))
            InvoiceTable(order)
        } else if (order.itemsPreview.isNotEmpty()) {
            Spacer(Modifier.height(Rahal.space.md))
            RahalDivider()
            Spacer(Modifier.height(Rahal.space.sm))
            KeyValue(
                pluralStringResource(R.plurals.ord_items_n, order.itemsCount, order.itemsCount),
                order.itemsPreview,
            )
        }

        if (!invoice) {
            Spacer(Modifier.height(Rahal.space.sm))
            RahalDivider()
            Spacer(Modifier.height(Rahal.space.sm))
        }
        // ══════════════════════════════════════════════════════════════
        // **والطلبُ الخاصُّ عقدُ عرضٍ يُؤكَّد** (Batch 2c) — لا فاتورةٌ ثابتة
        // ══════════════════════════════════════════════════════════════
        //
        // **قبل الاتفاق: بانتظار التكلفة. وحين يصل العرضُ: بطاقتُه وزرُّ
        // التأكيد واختيارُ الدفع. وبعد التأكيد: الحجزُ إن كان محفظة.**
        if (order.kind == "custom") {
            CustomQuoteSection(order, walletBalance, onConfirmQuote, confirming, onRejectQuote)
        } else if (!invoice) {
            if (order.subtotal > 0) KeyValue(stringResource(R.string.ord_subtotal), money(order.subtotal))
            com.rahalgo.customer.DeliveryFeeRow(stringResource(R.string.ord_delivery), order.deliveryFee, order.freeWaived)
            if (order.discount > 0) {
                KeyValue(stringResource(R.string.ord_discount), "-" + money(order.discount))
            }
            if (order.prizeDiscount > 0) {
                KeyValue(stringResource(R.string.ord_prize_discount), "-" + money(order.prizeDiscount))
            }
            // **والإجماليُّ برقمٍ كبيرٍ تحت خطّ** (تدقيقُ التصميم ٢٠٢٦-١٠-٢٧) — كان سطراً عاديّاً.
            Spacer(Modifier.height(Rahal.space.xs))
            RahalDivider()
            Spacer(Modifier.height(Rahal.space.xs))
            com.rahalgo.ui.SumLine(
                stringResource(R.string.ord_total),
                money(order.total),
                strong = true,
                color = Rahal.colors.brand,
            )
        }

        // ══════════════════════════════════════════════════════════════
        // **والبطاقةُ هي سطحُ الطلبِ الأوّل — فتحمل ما يُعرِّفه** (`CUST-14-021`،
        // قرارُ المالك §40.15-4): وقتُ الطلبِ، وطريقةُ الدفع، والعنوان.
        // ══════════════════════════════════════════════════════════════
        //
        // **بطاقةٌ بلا وقتٍ ولا دفعٍ ولا عنوانٍ تُقرأ إيصالاً ناقصاً** — ومن
        // شكا لم يعرف متى طلب ولا أين يُوصَّل ولا بمَ يدفع. **والبياناتُ في
        // النموذج أصلاً** (`createdAt`/`paymentMethod`/`addressText`) —
        // كانت تُجلَب ولا تُعرَض.
        Spacer(Modifier.height(Rahal.space.sm))
        RahalDivider()
        Spacer(Modifier.height(Rahal.space.sm))
        val ctx = LocalContext.current
        // **والعمرُ يمشي والشاشةُ مفتوحة** — انظر `rememberNow`.
        val now by com.rahalgo.ui.rememberNow()
        Since.text(ctx, order.createdAt, now).takeIf { it.isNotEmpty() }?.let {
            KeyValue(stringResource(R.string.ord_placed), it)
        }
        if (onChangeWalletScope != null) {
            // **كتلةُ الدفع: الطريقةُ الحاليّةُ بأيقونتها و«تغيير» يفتح الخيارات** (طلب المالك ٢٠٢٦-١١-٢٥).
            PayScopeRow(order, walletBalance, confirming, onChangeWalletScope)
        } else {
            KeyValue(
                stringResource(R.string.ord_payment),
                stringResource(
                    when (order.effectiveWalletScope) {
                        "delivery" -> R.string.ord_pay_wallet_delivery
                        "full" -> R.string.ord_pay_wallet_full
                        else -> if (order.payShamcash) R.string.sham_pay_option else R.string.cart_cash
                    },
                ),
            )
            if (order.tip > 0) {
                KeyValue(stringResource(R.string.tip_order_line), money(order.tip))
            }
        }
        // **الكابتن عند الباب والزبون اختار شام كاش** — الباركودُ والحسابُ والمبلغ.
        if (order.payShamcash && order.status == "at_dropoff" && order.cashDue > 0) {
            com.rahalgo.ui.ShamcashDoorCard(order.cashDue)
        }
        order.addressText.takeIf { it.isNotEmpty() }?.let {
            KeyValue(stringResource(R.string.ord_address), it)
        }

        // **وسببُ النهاية يُقال** — (قاعدةُ المحرّك: `cancel_reason` عند
        // كلّ نهايةٍ غير التسليم). **ومن أُلغي طلبُه بلا سببٍ يظنّ العطبَ
        // في المنصّة.**
        if (order.cancelReason.isNotEmpty()) {
            Spacer(Modifier.height(Rahal.space.sm))
            Text(
                text = order.cancelReason,
                color = Rahal.colors.danger,
                style = Rahal.type.caption,
            )
        }

        val actions = listOfNotNull(onCancel, onComplain, onRate, onChat, onReorder)
        if (actions.isEmpty() && onHide == null) return@RahalCard

        // ══════════════════════════════════════════════════════════════
        // **الأفعالُ سطران: الثانويّةُ متساويةٌ ثمّ الأساسيُّ بعرض البطاقة** (إعادةُ التصميم ٢٠٢٦-١١-١١)
        // ══════════════════════════════════════════════════════════════
        //
        // **كانت أربعةُ أزرارٍ في صفٍّ واحد** فتنضغط كلماتُها على ٣٦٠ بخطٍّ ١٫٣. **والحديثُ
        // والشكوى بديلان متساويان، والإلغاءُ أو التقييمُ فعلٌ واحدٌ مقصود** — فيأخذ السطرَ كلَّه.
        val secondary = listOfNotNull(onChat, onComplain)
        if (secondary.isNotEmpty()) {
            Spacer(Modifier.height(Rahal.space.md))
            Row(horizontalArrangement = Arrangement.spacedBy(Rahal.space.sm)) {
                // **وحديثُ السائق قبل الشكوى** — **ومن يستطيع أن يسأل لا
                // يشكو**: أكثرُ الشكاوى سوءُ فهمٍ يحلّه سطر.
                onChat?.let {
                    RahalOutlineButton(
                        onClick = it,
                        tone = Tone.Accent,
                        modifier = Modifier.weight(1f),
                    ) { Text(stringResource(R.string.ord_chat), maxLines = 1) }
                }
                onComplain?.let {
                    RahalOutlineButton(onClick = it, modifier = Modifier.weight(1f)) {
                        Text(stringResource(R.string.ord_complain), maxLines = 1)
                    }
                }
            }
        }
        // **والإلغاءُ أحمرُ لأنّه لا يُتراجع عنه.**
        onCancel?.let {
            Spacer(Modifier.height(Rahal.space.sm))
            RahalButton(
                onClick = it,
                tone = Tone.Danger,
                modifier = Modifier.fillMaxWidth(),
            ) { Text(stringResource(R.string.ord_cancel), maxLines = 1) }
        }
        onRate?.let {
            Spacer(Modifier.height(Rahal.space.sm))
            RahalButton(onClick = it, modifier = Modifier.fillMaxWidth()) {
                Text(stringResource(R.string.ord_rate))
            }
        }
        onReorder?.let {
            Spacer(Modifier.height(Rahal.space.sm))
            com.rahalgo.ui.RahalOutlineButton(onClick = it, modifier = Modifier.fillMaxWidth()) {
                Text(stringResource(R.string.ord_reorder))
            }
        }
        onHide?.let {
            com.rahalgo.ui.RahalTextButton(onClick = it, tone = com.rahalgo.ui.Tone.Danger) {
                Text(stringResource(R.string.ord_hide_one))
            }
        }
    }
}

/**
 * ══════════════════════════════════════════════════════════════════════
 * **عقدُ عرضِ الطلب المخصَّص في البطاقة** (Batch 2c)
 * ══════════════════════════════════════════════════════════════════════
 *
 * ثلاثُ حالات: **بانتظار التكلفة** (لم يُتّفق بعد) · **عرضٌ يُؤكَّد**
 * (وصل المبلغُ ولم يؤكّده الزبون، أو تغيّر فبطل تأكيدُه) · **مؤكَّد**
 * (يُظهر الحجزَ إن كان محفظة). **والمحفظةُ لا تُعرَض إلّا إن غطّى رصيدُها
 * المبلغَ** — والمحرّكُ سلطانٌ على كلّ حال.
 */
@Composable
private fun CustomQuoteSection(
    order: MyOrder,
    walletBalance: Long,
    onConfirmQuote: ((String, Long) -> Unit)?,
    confirming: Boolean,
    onRejectQuote: (() -> Unit)? = null,
) {
    val goods = order.customGoodsAmount
    // (B) لم يُتّفق على السعر بعد — بانتظار تحديد التكلفة.
    if (goods == null) {
        // **وأجرةُ المنصّة تُقال برقمها** (٢٠٢٦-١٠-١٤) — كانت الأمانةُ بأجرةٍ مفروضةٍ
        // تقول «يحدّدها السائق عند الاتفاق» و«بانتظار تحديد التكلفة»، **ولا اتّفاقَ فيها.**
        // والسياسةُ من إعدادات الخدمة نفسِها التي سعّرت شاشةَ الطلب (`Serving`).
        val fixed = com.rahalgo.customer.Serving.customFeeAdminDefined
        val fee = order.customFee ?: com.rahalgo.customer.Serving.customFeeFor(order.customMode)
        KeyValue(
            stringResource(R.string.ord_delivery),
            if (fixed) money(fee) else stringResource(R.string.ord_delivery_on_deal),
        )
        // **وعرضُ التوصيل المجاني يُذكَر بصيغةٍ صادقة** (تدقيقُ ٢٠٢٦-١٠-٢٧) — شاشةُ الإنشاء
        // قالت «مجانية»، **والعرضُ يُحجز عند تحديد السعر لا قبله.**
        if (com.rahalgo.customer.FreeOffer.state.customOn(order.customMode)) {
            Spacer(Modifier.height(Rahal.space.xs))
            Text(
                stringResource(R.string.free_custom_pending),
                color = Rahal.colors.success,
                style = Rahal.type.caption,
                fontWeight = FontWeight.Bold,
            )
        }
        // **وطلبٌ انتهى (أُلغي أو تعذّر) لا يُقال له «الإجمالي يُعرف بعد…»** (قرارُ المالك
        // ٢٠٢٦-١٠-٣٠) — سطرٌ ينتظر ما لن يأتي.
        if (!ended(order.status)) {
            Spacer(Modifier.height(Rahal.space.sm))
            Text(
                stringResource(
                    when {
                        fixed && order.customMode == "amanah" && order.amanahDirection == "send" -> R.string.cst_amanah_pay_send
                        fixed && order.customMode == "amanah" -> R.string.cst_amanah_pay
                        fixed -> R.string.cst_total_pending
                        else -> R.string.ord_awaiting_quote
                    },
                ),
                color = Rahal.colors.inkMuted,
                style = Rahal.type.caption,
            )
        }
        return
    }

    val confirmedCurrent =
        order.quoteConfirmedAt != null && order.quoteConfirmedVersion == order.quoteVersion

    // (C) بطاقةُ المبلغ — تُعرَض دائماً حين يُعرَف.
    QuoteAmounts(order)

    // (K) بعد التأكيد — يُظهر الحجزَ من المحفظة إن وُجد، ولا زرَّ.
    if (confirmedCurrent) {
        if (order.customReservedAmount > 0) {
            Spacer(Modifier.height(Rahal.space.sm))
            Text(
                stringResource(R.string.ord_reserved_note, money(order.customReservedAmount)),
                color = Rahal.colors.inkMuted,
                style = Rahal.type.caption,
            )
        }
        return
    }

    // **ولا تأكيدَ بعد نهايةٍ ولا في السجلّ.**
    if (onConfirmQuote == null || ended(order.status)) return

    // ══════════════════════════════════════════════════════════════════
    // **وبعد الاستلام: سعرٌ رفعه المكتبُ يُؤكَّد أو يُرفض** (قرارُ المالك ٢٠٢٦-١٠-١٥)
    // ══════════════════════════════════════════════════════════════════
    //
    // **تأكيدٌ قائمٌ بنسخةٍ سبقتها أخرى** — والتسليمُ موقوفٌ حتّى يؤكّد. **ومن رفض
    // يبقى طلبُه حيث هو** والمكتبُ يتّصل به؛ فيُقال له ذلك ولا يُعاد السؤال.
    // **والرفضُ من أوّل سعرٍ كذلك** (٢٠٢٦-١٠-١٦) — لا بعد التعديل وحده.
    if (order.quoteRejectedAt != null) {
        Spacer(Modifier.height(Rahal.space.sm))
        Text(
            stringResource(R.string.ord_quote_rejected_note),
            color = Rahal.colors.inkMuted,
            style = Rahal.type.caption,
        )
        return
    }

    QuoteConfirmPanel(order, walletBalance, onConfirmQuote, confirming, onRejectQuote)
}

/**
 * **أينتظر هذا الطلبُ تأكيدَ سعره الآن؟** — شرطُ القسم في البطاقة نفسُه.
 *
 * **ونسختان من الشرط تفترقان يوما** — فتسأل النافذةُ عن طلبٍ لا تعرض بطاقتُه
 * زرّاً، أو تسكت عن طلبٍ ينتظر. **فالنافذةُ (`QuoteConfirmDialog`) تقرأ هذه.**
 */
internal fun quotePending(order: MyOrder): Boolean {
    if (order.kind != "custom" || order.customGoodsAmount == null) return false
    if (order.quoteConfirmedAt != null && order.quoteConfirmedVersion == order.quoteVersion) return false
    if (ended(order.status)) return false
    // **ومن رفض السعرَ الجديد لا يُسأل ثانية** — المكتبُ يتّصل به.
    // **ومن رفض لا يُسأل ثانيةً حتّى يعدّل المكتب** — والتعديلُ يمحو علامةَ الرفض.
    return order.quoteRejectedAt == null
}

/**
 * **المجموعُ القديمُ المؤكَّد حين تغيّر السعرُ بعد التأكيد** (قرارُ المالك ٢٠٢٦-١١-٠٦) — طلبُ
 * الكابتن أو تعديلُ المكتب. **والفارغُ: لا قديمَ أو هو نفسُه.**
 */
internal fun quoteWasTotal(order: MyOrder): Long? {
    if (order.quoteConfirmedVersion == null || order.quoteConfirmedVersion == order.quoteVersion) return null
    return order.quoteConfirmedTotal?.takeIf { it != order.total }
}

/**
 * **مبالغُ العرض** — ثمنُ البضاعة والأجرةُ والمجموع، **في البطاقة والنافذة معاً.**
 *
 * **والأمانةُ بلا ثمنِ بضاعة، والمشترياتُ قبل الشراء «بعد الشراء»** (قرارُ المالك
 * ٢٠٢٦-١٠-٠٣: الأجرةُ أوّلاً ثمّ الثمن).
 */
@Composable
private fun QuoteAmounts(order: MyOrder) {
    val goods = order.customGoodsAmount ?: return
    if (order.customMode != "amanah") {
        KeyValue(
            stringResource(R.string.ord_goods),
            when {
                order.customGoodsPending -> stringResource(R.string.ord_goods_after_purchase)
                // **بالدولار كما كتبه الكابتن** (قرارُ المالك ٢٠٢٦-١١-٠٩) — لا تحويلَ ولا جمعَ مع الليرة.
                order.customGoodsUsd != null -> amountText(order.customGoodsUsd!!, "USD")
                else -> money(goods)
            },
        )
    }
    // **والأجرةُ المُعفاةُ تُقال «مجاني 🎁» والأصلُ مشطوب** (تدقيقُ ٢٠٢٦-١٠-٢٧) — كالطلب
    // العاديّ (`DeliveryFeeRow`)؛ **كانت «التوصيل 0 ل.س».** والمحرّكُ يردّ `custom_fee` بما يدفعه.
    com.rahalgo.customer.DeliveryFeeRow(
        stringResource(R.string.ord_delivery),
        order.customFee ?: 0L,
        order.freeWaived,
    )
    Spacer(Modifier.height(Rahal.space.xs))
    RahalDivider()
    Spacer(Modifier.height(Rahal.space.xs))
    // **وبضاعةُ الدولار خارجَ المجموع** (٢٠٢٦-١١-٠٩): `total` هو التوصيلُ وحدَه بالليرة، والدولارُ كاشٌ للكابتن.
    val usdGoods = order.customGoodsUsd != null && !order.customGoodsPending
    com.rahalgo.ui.SumLine(
        stringResource(if (usdGoods) R.string.ord_total_syp else R.string.ord_total),
        money(order.total),
        strong = true,
        color = Rahal.colors.brand,
    )
    if (usdGoods) {
        Spacer(Modifier.height(Rahal.space.xs))
        Text(
            stringResource(R.string.ord_goods_usd_cash_note),
            color = Rahal.colors.inkMuted,
            style = Rahal.type.caption,
        )
    }
}

/**
 * **تأكيدُ العرض: ملاحظةُ الرفع، واختيارُ الدفع، وزرّا القبول والرفض.**
 *
 * **في البطاقة والنافذة بشكلٍ واحد** — ونسختان تفترقان في عنوان زرٍّ أو في
 * بوّابة المحفظة. **و`onRejectQuote` فارغٌ لا رفضَ فيه.**
 */
@Composable
private fun QuoteConfirmPanel(
    order: MyOrder,
    walletBalance: Long,
    onConfirmQuote: (String, Long) -> Unit,
    confirming: Boolean,
    onRejectQuote: (() -> Unit)?,
) {
    val amanah = order.customMode == "amanah"
    val total = order.total
    val reconfirm = order.quoteConfirmedVersion != null
    if (reconfirm) {
        Spacer(Modifier.height(Rahal.space.sm))
        Text(
            stringResource(R.string.ord_quote_raised_note),
            color = Rahal.colors.ink,
            style = Rahal.type.caption,
        )
        // **«كان X» فوق المجموع الجديد** (قرارُ المالك ٢٠٢٦-١١-٠٦: الزبون يشوف القديم والجديد).
        quoteWasTotal(order)?.let { was ->
            Spacer(Modifier.height(Rahal.space.xs))
            Text(
                stringResource(R.string.ord_quote_was, money(was), money(total)),
                color = Rahal.colors.ink,
                style = Rahal.type.body,
                fontWeight = FontWeight.Bold,
            )
        }
    }

    // (C/D) يحتاج تأكيداً: أكّد المبلغ واختر الدفع.
    // **وحجزُ هذا الطلب نفسِه يُحسب** — يُفكّ عند التأكيد قبل حجز الجديد، فرصيدٌ
    // متاحٌ ناقصٌ عن المجموع قد يكفيه مع ما حُجز له أصلاً.
    val ownReserved = if (order.paymentMethod == "wallet") order.customReservedAmount else 0L
    // **ثلاثُ طرق دفع** (قرارُ المالك ٢٠٢٦-١١-٢٠): كاش · التوصيل من المحفظة والباقي كاش (حين يغطّي
    // الرصيدُ الأجرة) · الكل من المحفظة (حين يغطّي الرصيدُ المجموعَ كلَّه).
    val deliveryPart = order.deliveryFee.coerceIn(0L, maxOf(total, 0L))
    val deliveryOk = deliveryPart > 0 && walletBalance + ownReserved >= deliveryPart
    val fullOk = total > 0 && walletBalance + ownReserved >= total
    val walletOk = deliveryOk || fullOk
    var method by rememberSaveable(order.id, order.quoteVersion) { mutableStateOf("cash") }
    // (J) المحفظةُ لا تبقى مختارةً إن لم تعُد كافية قبل التأكيد.
    if ((method == "delivery" && !deliveryOk) || (method == "full" && !fullOk)) method = "cash"
    // **إكرامية الكابتن** — مع المحفظة وحدَها، وتُرسَل مع التأكيد.
    var tip by rememberSaveable(order.id, order.quoteVersion) { mutableStateOf(0L) }

    Spacer(Modifier.height(Rahal.space.md))
    RahalDivider()
    Spacer(Modifier.height(Rahal.space.sm))
    Text(
        stringResource(if (walletOk) R.string.ord_confirm_prompt else R.string.ord_confirm_amount),
        color = Rahal.colors.ink,
        style = Rahal.type.body,
        fontWeight = FontWeight.Bold,
    )
    Spacer(Modifier.height(Rahal.space.sm))
    // **والمحفظةُ خيارٌ فقط إن غطّى رصيدُها المبلغَ** — وإلّا سطرٌ واحدٌ «الدفع: نقداً
    // عند الاستلام» لا رقاقةٌ وحيدةٌ وسطرُ «رصيدك لا يكفي» (قرارُ المالك ٢٠٢٦-١٠-٣٠).
    // والطريقةُ تبقى `cash` كما كانت.
    if (walletOk) {
        // **خيارُ الدفع بشكل السلّة نفسِه** — بطاقةٌ بدائرة اختيار (`PayChoice`)، لا رقاقةٌ تُقرأ وسماً.
        Column(verticalArrangement = Arrangement.spacedBy(Rahal.space.sm)) {
            com.rahalgo.customer.cart.PayChoice(
                text = stringResource(R.string.cart_cash),
                on = method == "cash",
                modifier = Modifier.fillMaxWidth(),
            ) { method = "cash" }
            if (fullOk) {
                com.rahalgo.customer.cart.PayChoice(
                    text = stringResource(R.string.cart_wallet_full),
                    on = method == "full",
                    modifier = Modifier.fillMaxWidth(),
                ) { method = "full" }
            }
            if (deliveryOk) {
                com.rahalgo.customer.cart.PayChoice(
                    text = stringResource(R.string.cart_wallet_delivery),
                    on = method == "delivery",
                    modifier = Modifier.fillMaxWidth(),
                ) { method = "delivery" }
            }
        }
    } else {
        Text(
            stringResource(R.string.ord_pay_cash_only),
            color = Rahal.colors.ink,
            style = Rahal.type.body,
        )
    }
    // **المحفظةُ ليرةٌ فقط** (٢٠٢٦-١١-٠٩): مع بضاعةٍ بالدولار تدفع التوصيلَ وحدَه، والدولارُ كاش.
    if (method == "delivery" && order.customGoodsUsd != null) {
        Spacer(Modifier.height(Rahal.space.sm))
        Text(
            stringResource(R.string.ord_wallet_delivery_only),
            color = Rahal.colors.ink,
            style = Rahal.type.caption,
        )
    }
    if (method != "cash") {
        Spacer(Modifier.height(Rahal.space.md))
        com.rahalgo.customer.cart.TipChooser(tip = tip, onTip = { tip = it })
    }
    Spacer(Modifier.height(Rahal.space.md))
    // **والقبولُ أخضرُ ممتلئ** (طلبُ المالك ٢٠٢٦-١٠-١٨) — كان أزرقَ يُقرأ «متابعة».
    RahalButton(
        onClick = { onConfirmQuote(method, if (method == "cash") 0L else tip) },
        enabled = !confirming,
        tone = com.rahalgo.ui.PriceConfirm.Accept,
        modifier = Modifier.fillMaxWidth(),
    ) {
        if (confirming) {
            CircularProgressIndicator(Modifier.size(Rahal.icon.sm), strokeWidth = Rahal.stroke.focus)
        } else {
            Text(
                stringResource(
                    when {
                        amanah || order.customGoodsPending -> R.string.ord_confirm_fee
                        else -> R.string.ord_confirm_goods
                    },
                ),
            )
        }
    }
    // ══════════════════════════════════════════════════════════════════
    // **والرفضُ زرٌّ أحمرُ ممتلئ — ويُسأل قبله** (قرارُ المالك ٢٠٢٦-١٠-١٥)
    // ══════════════════════════════════════════════════════════════════
    //
    // **كان زرّاً نصّيّاً لا يكاد يُرى** — والرفضُ يوقف الطلبَ حتّى يتّصل المكتب،
    // **فضغطةٌ عابرةٌ عليه لا تُرَدّ.** فصار زرّاً أحمرَ بعرض البطاقة **وسؤالاً قبله.**
    if (onRejectQuote != null) {
        var askReject by rememberSaveable(order.id, order.quoteVersion) { mutableStateOf(false) }
        Spacer(Modifier.height(Rahal.space.sm))
        RahalButton(
            onClick = { askReject = true },
            enabled = !confirming,
            tone = com.rahalgo.ui.PriceConfirm.Reject,
            modifier = Modifier.fillMaxWidth(),
        ) {
            Text(stringResource(R.string.ord_quote_reject))
        }
        if (askReject) {
            ConfirmDialog(
                title = stringResource(R.string.ord_quote_reject_title),
                body = stringResource(R.string.ord_quote_reject_body),
                confirm = stringResource(R.string.ord_quote_reject_yes),
                onConfirm = onRejectQuote,
                onDismiss = { askReject = false },
            )
        }
    }
}

/**
 * ══════════════════════════════════════════════════════════════════════
 * **نافذةُ تأكيد السعر — تظهر من أيّ شاشة** (قرارُ المالك ٢٠٢٦-١٠-١٥)
 * ══════════════════════════════════════════════════════════════════════
 *
 * **كان التأكيدُ قسماً في بطاقة الطلب وحدَها** — ومن كان في السوق حين وصل السعرُ
 * لا يعرف أنّ طلبَه موقوفٌ عليه. **فصار نافذةً يركّبها الغلاف** (`MainActivity`)
 * فوق أيّ شاشة، بالمبالغ واختيار الدفع وزرّي القبول والرفض نفسِها.
 *
 * **وإغلاقُها لا يُلغي شيئاً** — القسمُ يبقى في البطاقة، **وتعود النافذةُ في الفتح
 * التالي أو حين تتبدّل نسخةُ العرض** (`OrdersViewModel.dismissQuote`).
 */
@Composable
fun QuoteConfirmDialog(
    order: MyOrder,
    walletBalance: Long,
    confirming: Boolean,
    onConfirmQuote: (String, Long) -> Unit,
    onRejectQuote: () -> Unit,
    onDismiss: () -> Unit,
) {
    // **ولا «لاحقاً» ولا إغلاقَ بلمسةٍ خارجها** (قرارُ المالك ٢٠٢٦-١٠-١٦: «لازم يرفض أو
    // يقبل مباشر») — **فالسائقُ ينتظر ثمنَ بضاعةٍ اشتراها.**
    com.rahalgo.ui.RahalDialog(
        onDismissRequest = {},
        properties = androidx.compose.ui.window.DialogProperties(
            dismissOnBackPress = false,
            dismissOnClickOutside = false,
        ),
        title = {
            Text(
                stringResource(R.string.ord_quote_dialog_title, order.number),
                fontWeight = FontWeight.Bold,
            )
        },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState())) {
                // **وما طلبه يُقال بلفظه** — ومن له طلبان يعرف أيَّهما يؤكّد.
                if (order.customRequest.isNotEmpty()) {
                    Text(
                        text = stringResource(R.string.ord_wanted) + " " + order.customRequest,
                        color = Rahal.colors.ink,
                        style = Rahal.type.body,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Spacer(Modifier.height(Rahal.space.sm))
                }
                QuoteAmounts(order)
                QuoteConfirmPanel(order, walletBalance, onConfirmQuote, confirming, onRejectQuote)
            }
        },
        confirmButton = {},
    )
}

private fun ended(status: String): Boolean =
    status in setOf("delivered", "cancelled", "failed", "rejected")

/**
 * ══════════════════════════════════════════════════════════════════════
 * **اسمُ المرحلة بالعربيّة — ولا شيءَ غيرُه في الجهاز**
 * ══════════════════════════════════════════════════════════════════════
 *
 * **المحرّكُ يقول أيَّ المراحلِ وأينَ هو منها** (`stages/stage_at`)،
 * **والجهازُ يترجم المفتاح** — لا يزيد ولا ينقص ولا يرتّب.
 *
 * **وكانت المراحلُ مكتوبةً هنا بيد** فسقطت منها «وصل إليك»
 * (٢٠٢٦-٠٨-١٥): **قائمةٌ تُكتب مرّتين تفترق مرّة.**
 *
 * **ومفتاحٌ لا نعرفه يُترك بلا اسمٍ لا برمزه** (٢٠٢٦-١٠-١٨) — ولا رمزَ
 * إنكليزيٌّ تحت عقدة الشريط؛ **والحارسُ (`RawCodeTest`) يكشف مرحلةً زِيدت بلا اسم.**
 */
@Composable
private fun stageLabel(key: String, amanah: Boolean = false): String = when (key) {
    // ══════════════════════════════════════════════════════════════════
    // **أسماءٌ قصيرةٌ للشريط وحدَه** (قرارُ المالك ٢٠٢٦-١٠-١٥)
    // ══════════════════════════════════════════════════════════════════
    //
    // **كلُّ اسمٍ سطرٌ واحدٌ تحت عقدته** — و«السائق في طريقه لشراء طلبك» لا تسع.
    // **والأسماءُ الطويلةُ باقيةٌ لغير الشريط** (`st_*` وحالُ الطلب في الشارة).
    // **والأمانةُ تُستلم لا تُشترى** — فلها لفظاها.
    "buying" -> stringResource(if (amanah) R.string.stg_buying_amanah else R.string.stg_buying)
    "bought" -> stringResource(if (amanah) R.string.stg_bought_amanah else R.string.stg_bought)
    "waiting" -> stringResource(R.string.stg_waiting)
    "accepted" -> stringResource(R.string.stg_accepted)
    "preparing" -> stringResource(R.string.stg_preparing)
    "seeking" -> stringResource(R.string.stg_seeking)
    "on_the_way" -> stringResource(R.string.stg_on_the_way)
    "arrived" -> stringResource(R.string.stg_arrived)
    "delivered" -> stringResource(R.string.stg_delivered)
    else -> ""
}

/**
 * ══════════════════════════════════════════════════════════════════════
 * **الفاتورةُ سطرٌ لكلّ عنصر — بقاعدة التطبيقات كلِّها** (قرارُ المالك ٢٠٢٦-١٠-٣٠)
 * ══════════════════════════════════════════════════════════════════════
 *
 * «شاورما دبل × 3 ........ 90 ل.س» · «بندورة × 1 كيلو ........ 600 ل.س» ·
 * «بوط أسود × 1 نمرة 40 ........ 9,100 ل.س». **والنصُّ من `invoiceLineText` المشترك**
 * (`mobile/ui/Invoice.kt`) — لا يُكتب اسمُ مجموعة الخيار، والوزنُ والنمرةُ بعد العدد،
 * وباقي القيم تُلحق بالاسم. **والمشروباتُ (`drink_for`) كلُّها تحت الأصناف مجموعةً** (`invoiceOrder`). ثمّ خطٌّ فالمجموعُ
 * والتوصيلُ والخصمُ والإجماليّ. **والفاتورةُ كلُّها تُرى.**
 */
@Composable
internal fun InvoiceTable(order: MyOrder) {
    com.rahalgo.ui.InvoiceLines(order.items.orEmpty().map { it.toInvoiceLine() })
    Spacer(Modifier.height(Rahal.space.sm))
    RahalDivider()
    Spacer(Modifier.height(Rahal.space.sm))
    Column(verticalArrangement = Arrangement.spacedBy(Rahal.space.xs)) {
        if (order.subtotal > 0) {
            com.rahalgo.ui.InvoiceRow(stringResource(R.string.ord_subtotal), money(order.subtotal))
        }
        if (order.freeWaived > 0) {
            // **والأجرةُ المُعفاةُ: الأصلُ مشطوبٌ جنب ما يُدفع** — كـ`DeliveryFeeRow`.
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                Text(
                    stringResource(R.string.ord_delivery),
                    color = Rahal.colors.inkMuted,
                    style = Rahal.type.caption,
                    modifier = Modifier.weight(1f),
                )
                Text(
                    money(order.deliveryFee + order.freeWaived),
                    color = Rahal.colors.inkMuted,
                    style = Rahal.type.meta,
                    textDecoration = androidx.compose.ui.text.style.TextDecoration.LineThrough,
                )
                Spacer(Modifier.width(Rahal.space.sm))
                Text(
                    if (order.deliveryFee > 0) money(order.deliveryFee) else stringResource(R.string.free_badge),
                    color = if (order.deliveryFee > 0) Rahal.colors.ink else Rahal.colors.success,
                    fontWeight = if (order.deliveryFee > 0) FontWeight.Normal else FontWeight.Bold,
                    style = Rahal.type.caption.copy(fontFeatureSettings = "tnum"),
                )
            }
        } else {
            com.rahalgo.ui.InvoiceRow(stringResource(R.string.ord_delivery), money(order.deliveryFee))
        }
        if (order.discount > 0) {
            com.rahalgo.ui.InvoiceRow(
                stringResource(R.string.ord_discount),
                "-" + money(order.discount),
                amountColor = Rahal.colors.success,
            )
        }
        if (order.prizeDiscount > 0) {
            com.rahalgo.ui.InvoiceRow(
                stringResource(R.string.ord_prize_discount),
                "-" + money(order.prizeDiscount),
                amountColor = Rahal.colors.success,
            )
        }
        Spacer(Modifier.height(Rahal.space.xxs))
        com.rahalgo.ui.InvoiceRow(stringResource(R.string.ord_total), money(order.total), strong = true)
    }
}

/** **بندُ طلب الزبون سطراً في الفاتورة** — بالقاعدة المشتركة (`invoiceLineText`). */
internal fun MyOrderLine.toInvoiceLine(): com.rahalgo.ui.InvoiceLine = com.rahalgo.ui.InvoiceLine(
    id = id,
    drinkFor = drinkFor,
    text = com.rahalgo.ui.invoiceLineText(name, qty, options.orEmpty().map { it.group to it.name }),
    amount = unitPrice * qty,
    note = note,
    name = name,
    qty = qty,
    options = options.orEmpty().map { it.group to it.name },
    returned = returned,
    imageUrl = imageUrl,
    thumbUrl = imageThumbUrl,
)

/**
 * **تبديلُ الدفع من المحفظة — لحد ما يوصل الكابتن للباب** (قرارُ المالك ٢٠٢٦-١١-٠٩).
 *
 * **كلُّ خيارٍ يظهر حين يغطّيه الرصيد** (المتاحُ + ما دُفع أو حُجز لهذا الطلب)، والخاصُّ بعد
 * تأكيد سعره وحدَه. مرآةُ `PayScope` في موقع الزبون.
 */
@Composable
private fun PayScopeRow(order: MyOrder, walletBalance: Long, busy: Boolean, onChange: (String, Boolean?, Long?) -> Unit) {
    val shamOn = com.rahalgo.ui.rememberShamcashInfo()?.payOnDeliveryEnabled == true
    // **ترك شام كاش للمحفظة بيمسح العلم صراحةً** — والإكرامية للمحفظة بس.
    val shamOff: Boolean? = if (order.payShamcash) false else null
    // **التحويلُ إلى المحفظة يسأل عن الإكرامية** (إن فُعّلت) قبل الإرسال.
    androidx.compose.runtime.LaunchedEffect(Unit) { com.rahalgo.customer.cart.TipConfig.ensure() }
    var pendingScope by rememberSaveable(order.id) { mutableStateOf<String?>(null) }
    var pendingTip by rememberSaveable(order.id) { mutableStateOf(0L) }
    val toWallet = { target: String ->
        if (com.rahalgo.customer.cart.TipConfig.tips?.enabled == true) {
            pendingTip = 0L
            pendingScope = target
        } else {
            onChange(target, shamOff, null)
        }
    }
    pendingScope?.let { target ->
        com.rahalgo.ui.RahalDialog(
            onDismissRequest = { pendingScope = null },
            title = { Text(stringResource(R.string.ord_change_pay), fontWeight = FontWeight.Bold) },
            text = {
                Column(Modifier.verticalScroll(rememberScrollState())) {
                    com.rahalgo.customer.cart.TipChooser(tip = pendingTip, onTip = { pendingTip = it })
                }
            },
            confirmButton = {
                com.rahalgo.ui.RahalButton(
                    onClick = {
                        pendingScope = null
                        onChange(target, shamOff, pendingTip.takeIf { it > 0 })
                    },
                    enabled = !busy,
                ) { Text(stringResource(R.string.tip_confirm)) }
            },
            dismissButton = {
                RahalTextButton(onClick = { pendingScope = null }) {
                    Text(stringResource(R.string.tip_cancel))
                }
            },
        )
    }
    val custom = order.kind == "custom"
    val confirmed = order.quoteConfirmedVersion != null && order.quoteConfirmedVersion == order.quoteVersion
    val ended = order.status in setOf("delivered", "cancelled", "rejected", "failed", "refunded")
    val scope = order.effectiveWalletScope
    val own = if (custom) order.customReservedAmount else order.walletPaid
    val budget = walletBalance + own
    val deliveryPart = order.deliveryFee.coerceIn(0L, maxOf(order.total, 0L))
    // **«الكل من المحفظة» يظهر حين يغطّي الرصيدُ المجموعَ كلَّه** (قرارُ المالك ٢٠٢٦-١١-٢٠) — أو الطلبُ عليه أصلاً.
    val showFull = (order.total > 0 && budget >= order.total) || scope == "full"
    val showDelivery = (deliveryPart > 0 && budget >= deliveryPart) || scope == "delivery"
    // **قواعدُ الإظهار كما كانت** — ما تغيّر إلّا الشكل: الطريقةُ الحاليّةُ تُرى دائماً، و«تغيير» حين يجوز.
    val canChange = !(ended || order.status == "at_dropoff" || (custom && !confirmed)) &&
        (order.kind == "standard" || custom) &&
        (showFull || showDelivery || shamOn || order.payShamcash)
    val onCash = scope == "none" && !order.payShamcash
    val onSham = scope == "none" && order.payShamcash
    var open by rememberSaveable(order.id) { mutableStateOf(false) }
    val shape = Rahal.shape.md
    Column(
        Modifier
            .fillMaxWidth()
            .padding(vertical = Rahal.space.xs)
            .clip(shape)
            .border(Rahal.stroke.hair, Rahal.colors.line, shape)
            .padding(Rahal.space.md),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            PayIcon(payIconFor(scope, order.payShamcash), on = true)
            Spacer(Modifier.width(Rahal.space.md))
            Column(Modifier.weight(1f)) {
                Text(
                    stringResource(R.string.ord_payment),
                    color = Rahal.colors.inkMuted,
                    style = Rahal.type.caption,
                )
                Text(
                    stringResource(
                        when (scope) {
                            "delivery" -> R.string.ord_pay_wallet_delivery
                            "full" -> R.string.ord_pay_wallet_full
                            else -> if (order.payShamcash) R.string.sham_pay_option else R.string.cart_cash
                        },
                    ),
                    color = Rahal.colors.ink,
                    style = Rahal.type.body,
                    fontWeight = FontWeight.Bold,
                )
                if (order.tip > 0) {
                    Text(
                        stringResource(R.string.ord_pay_tip_note, money(order.tip)),
                        color = Rahal.colors.inkMuted,
                        style = Rahal.type.caption,
                    )
                }
            }
            if (canChange) {
                RahalTextButton(onClick = { open = !open }) {
                    Text(stringResource(if (open) R.string.ord_pay_close else R.string.ord_pay_change))
                    Spacer(Modifier.width(Rahal.space.xs))
                    androidx.compose.material3.Icon(
                        painter = androidx.compose.ui.res.painterResource(com.rahalgo.ui.R.drawable.ic_chevron_down),
                        contentDescription = null,
                        modifier = Modifier
                            .size(Rahal.icon.xs)
                            .rotate(if (open) 180f else 0f),
                    )
                }
            }
        }
        if (canChange && open) {
            Spacer(Modifier.height(Rahal.space.sm))
            Text(
                stringResource(R.string.ord_change_pay_hint),
                color = Rahal.colors.inkMuted,
                style = Rahal.type.caption,
            )
            Spacer(Modifier.height(Rahal.space.sm))
            Column(verticalArrangement = Arrangement.spacedBy(Rahal.space.sm)) {
                PayOption(
                    com.rahalgo.ui.R.drawable.ic_banknotes,
                    stringResource(R.string.ord_pay_cash),
                    stringResource(R.string.ord_pay_cash_sub),
                    on = onCash,
                ) { if (!busy && (scope != "none" || order.payShamcash)) onChange("none", if (order.payShamcash) false else null, null) }
                if (shamOn || order.payShamcash) {
                    PayOption(
                        com.rahalgo.ui.R.drawable.ic_phone,
                        stringResource(R.string.sham_pay_option),
                        stringResource(R.string.ord_pay_sham_sub),
                        on = onSham,
                    ) { if (!busy && !onSham) onChange("none", true, null) }
                }
                if (showFull) {
                    PayOption(
                        com.rahalgo.ui.R.drawable.ic_wallet,
                        stringResource(R.string.cart_wallet_full),
                        stringResource(R.string.ord_pay_full_sub),
                        on = scope == "full",
                    ) { if (!busy && scope != "full") toWallet("full") }
                }
                if (showDelivery) {
                    PayOption(
                        com.rahalgo.ui.R.drawable.ic_wallet,
                        stringResource(R.string.cart_wallet_delivery),
                        stringResource(R.string.ord_pay_delivery_sub),
                        on = scope == "delivery",
                    ) { if (!busy && scope != "delivery") toWallet("delivery") }
                }
            }
        }
    }
}

private fun payIconFor(scope: String, sham: Boolean): Int = when {
    scope == "full" || scope == "delivery" -> com.rahalgo.ui.R.drawable.ic_wallet
    sham -> com.rahalgo.ui.R.drawable.ic_phone
    else -> com.rahalgo.ui.R.drawable.ic_banknotes
}

/** **أيقونةُ الدفع في مربّعٍ ملوَّنٍ خفيف** — بلون العلامة حين تكون مختارة. */
@Composable
private fun PayIcon(res: Int, on: Boolean) {
    Box(
        Modifier
            .size(Rahal.size.iconBox)
            .clip(Rahal.shape.md)
            .background(if (on) Rahal.colors.brand.copy(alpha = 0.12f) else Rahal.colors.line.copy(alpha = 0.4f)),
        contentAlignment = Alignment.Center,
    ) {
        androidx.compose.material3.Icon(
            painter = androidx.compose.ui.res.painterResource(res),
            contentDescription = null,
            tint = if (on) Rahal.colors.brand else Rahal.colors.inkMuted,
            modifier = Modifier.size(Rahal.icon.sm),
        )
    }
}

/** **خيارُ دفعٍ مدمج**: أيقونةٌ وعنوانٌ وشرحٌ بسطر، والمختارُ بلون العلامة وعلامة صحّ. */
@Composable
private fun PayOption(res: Int, title: String, sub: String, on: Boolean, onPick: () -> Unit) {
    val shape = Rahal.shape.md
    Row(
        Modifier
            .fillMaxWidth()
            .clip(shape)
            .border(if (on) Rahal.stroke.focus else Rahal.stroke.hair, if (on) Rahal.colors.brand else Rahal.colors.line, shape)
            .background(if (on) Rahal.colors.brand.copy(alpha = 0.06f) else androidx.compose.ui.graphics.Color.Transparent)
            .selectable(selected = on, role = androidx.compose.ui.semantics.Role.RadioButton, onClick = onPick)
            .padding(horizontal = Rahal.space.md, vertical = Rahal.space.sm),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        PayIcon(res, on)
        Spacer(Modifier.width(Rahal.space.md))
        Column(Modifier.weight(1f)) {
            Text(
                title,
                color = Rahal.colors.ink,
                style = Rahal.type.body,
                fontWeight = if (on) FontWeight.Bold else FontWeight.Normal,
            )
            Text(sub, color = Rahal.colors.inkMuted, style = Rahal.type.caption)
        }
        if (on) {
            Spacer(Modifier.width(Rahal.space.sm))
            androidx.compose.material3.Icon(
                painter = androidx.compose.ui.res.painterResource(com.rahalgo.ui.R.drawable.ic_check_mark),
                contentDescription = null,
                tint = Rahal.colors.brand,
                modifier = Modifier.size(Rahal.icon.sm),
            )
        }
    }
}

/**
 * **عنوانُ البطاقة** (تدقيق D3) — اسمُ المتجر إن وصل، **وللخاصّ لفظُه** (لا متجرَ له).
 *
 * **ومحرّكُنا اليوم لا يرسل اسمَ المتجر في طلب الزبون** (`merchant_name` خارجَ مسموحات
 * `AudienceCustomer`) — وقرارُ المالك القديم حجبُه. **فلا يُختلَق ولا يُغيَّر العقدُ هنا:**
 * العنوانُ البديلُ أوّلُ صنفٍ في الطلب و«+ كذا» إن تعدّدت الأصناف، وإلّا «طلبك». **وحين يُسمح
 * بالاسم من المحرّك يظهر هنا بلا تعديلٍ ثانٍ** (حقلُ `merchantName` جاهزٌ في النموذج).
 */
@Composable
private fun orderTitle(order: MyOrder): String {
    if (order.kind == "custom") {
        return stringResource(if (order.customMode == "amanah") R.string.ord_title_amanah else R.string.ord_title_custom)
    }
    if (order.merchantName.isNotBlank()) return order.merchantName
    // **«+N» أصنافٌ أخرى لا قطع** (قرارُ المالك ٢٠٢٦-١١-١١) — انظر `ItemsTitle`.
    return ItemsTitle.of(order).text().ifEmpty { stringResource(R.string.ord_title_fallback) }
}
