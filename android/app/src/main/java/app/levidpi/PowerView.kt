package app.levidpi

import android.animation.ValueAnimator
import android.content.Context
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.LinearGradient
import android.graphics.Paint
import android.graphics.Path
import android.graphics.RadialGradient
import android.graphics.RectF
import android.graphics.Shader
import android.view.HapticFeedbackConstants
import android.view.MotionEvent
import android.view.View
import android.view.animation.LinearInterpolator
import android.view.animation.PathInterpolator
import kotlin.math.hypot
import kotlin.math.min
import kotlin.math.roundToInt

/**
 * Ekranın ortasındaki aç/kapat düğmesi. Üzerindeki işaret uygulama ikonuyla
 * aynıdır: kapalıyken ok halkanın içinde durur, açılınca açıklıktan dışarı
 * çıkar; düğme renklenir ve çevresine dalgalar yayılır.
 */
class PowerView(context: Context) : View(context) {

    private val dp = resources.displayMetrics.density
    private val diskRadius = 84f * dp

    private val purple = context.getColor(R.color.brand_purple)
    private val blue = context.getColor(R.color.brand_blue)
    private val teal = context.getColor(R.color.brand_teal)
    private val surface = context.getColor(R.color.surface)
    private val outline = context.getColor(R.color.outline)
    private val idle = context.getColor(R.color.text_secondary)

    private var on = false
    private var progress = 0f // 0 kapalı, 1 açık
    private var press = 0f
    private var phase = 0f // dalgaların konumu
    private var down = false

    private val fill = Paint(Paint.ANTI_ALIAS_FLAG)
    private val gradient = Paint(Paint.ANTI_ALIAS_FLAG)
    private val glow = Paint(Paint.ANTI_ALIAS_FLAG)
    private val line = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.STROKE }

    // İşaret, ikon üreticisindeki (packaging/icon) ölçülerle çizilir.
    private val glyph = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        strokeCap = Paint.Cap.ROUND
        strokeJoin = Paint.Join.ROUND
        strokeWidth = 76f
    }
    private val ring = RectF(-230f, -230f, 230f, 230f)
    private val head = Path()

    private var toggleAnim: ValueAnimator? = null
    private var pressAnim: ValueAnimator? = null
    private val ripple = ValueAnimator.ofFloat(0f, 1f).apply {
        duration = 2800
        repeatCount = ValueAnimator.INFINITE
        interpolator = LinearInterpolator()
        addUpdateListener {
            phase = it.animatedValue as Float
            invalidate()
        }
    }

    init {
        isClickable = true
        isFocusable = true
    }

    fun setOn(value: Boolean, animate: Boolean) {
        if (value == on) return
        on = value
        toggleAnim?.cancel()
        val end = if (value) 1f else 0f
        if (animate && isLaidOut && ValueAnimator.areAnimatorsEnabled()) {
            toggleAnim = ValueAnimator.ofFloat(progress, end).apply {
                duration = 450
                interpolator = PathInterpolator(0.2f, 0f, 0f, 1f)
                addUpdateListener {
                    progress = it.animatedValue as Float
                    invalidate()
                }
                start()
            }
        } else {
            progress = end
            invalidate()
        }
        syncRipple()
    }

    /** Dalgalar yalnızca açıkken ve ekran görünürken döner. */
    private fun syncRipple() {
        val run = on && isAttachedToWindow && isShown && ValueAnimator.areAnimatorsEnabled()
        if (run && !ripple.isStarted) ripple.start()
        if (!run && ripple.isStarted) ripple.cancel()
    }

    override fun onAttachedToWindow() {
        super.onAttachedToWindow()
        syncRipple()
    }

    override fun onDetachedFromWindow() {
        ripple.cancel()
        super.onDetachedFromWindow()
    }

    override fun onVisibilityAggregated(isVisible: Boolean) {
        super.onVisibilityAggregated(isVisible)
        syncRipple()
    }

    override fun onMeasure(widthMeasureSpec: Int, heightMeasureSpec: Int) {
        setMeasuredDimension(
            getDefaultSize(suggestedMinimumWidth, widthMeasureSpec),
            resolveSize((300 * dp).roundToInt(), heightMeasureSpec)
        )
    }

    override fun onSizeChanged(w: Int, h: Int, oldw: Int, oldh: Int) {
        if (w == 0 || h == 0) return
        val cx = w / 2f
        val cy = h / 2f
        val r = diskRadius
        gradient.shader = LinearGradient(
            cx - r, cy - r, cx + r, cy + r,
            intArrayOf(purple, blue, teal), floatArrayOf(0f, 0.5f, 1f),
            Shader.TileMode.CLAMP
        )
        glow.shader = RadialGradient(
            cx, cy, min(w, h) / 2f,
            intArrayOf(fade(blue, 0.36f), fade(purple, 0.13f), fade(purple, 0f)),
            floatArrayOf(0.3f, 0.65f, 1f),
            Shader.TileMode.CLAMP
        )
    }

    override fun onDraw(canvas: Canvas) {
        val cx = width / 2f
        val cy = height / 2f
        val r = diskRadius * (1f - 0.05f * press)

        if (progress > 0f) {
            glow.alpha = (255 * progress).roundToInt()
            canvas.drawCircle(cx, cy, min(width, height) / 2f, glow)
        }

        // Kapalıyken iki sabit ince halka, açıkken dışa yayılan dalgalar.
        line.strokeWidth = 1.25f * dp
        if (progress < 1f) {
            line.color = fade(outline, 1f - progress)
            canvas.drawCircle(cx, cy, diskRadius * 1.3f, line)
            line.color = fade(outline, 0.55f * (1f - progress))
            canvas.drawCircle(cx, cy, diskRadius * 1.62f, line)
        }
        if (progress > 0f) {
            for (i in 0..1) {
                val ph = (phase + i * 0.5f) % 1f
                line.color = fade(mix(purple, teal, ph), (1f - ph) * (1f - ph) * 0.6f * progress)
                canvas.drawCircle(cx, cy, diskRadius * (1.06f + 0.7f * ph), line)
            }
        }

        fill.color = surface
        canvas.drawCircle(cx, cy, r, fill)
        if (progress < 1f) {
            line.strokeWidth = 1.5f * dp
            line.color = fade(outline, 1f - progress)
            canvas.drawCircle(cx, cy, r - line.strokeWidth / 2f, line)
        }
        if (progress > 0f) {
            gradient.alpha = (255 * progress).roundToInt()
            canvas.drawCircle(cx, cy, r, gradient)
        }

        // İşaret: halka + ok. Ok ucu kapalıyken halkanın içinde kalır.
        val s = r * 0.42f / 230f
        val d = 0.70710677f
        val tip = 140f + 210f * progress
        val arm = 112f + 28f * progress
        val tx = tip * d
        val ty = -tip * d
        canvas.save()
        canvas.translate(cx - 8.7f * s * progress, cy + 9f * s * progress)
        canvas.scale(s, s)
        glyph.color = mix(idle, Color.WHITE, progress)
        canvas.drawArc(ring, 5f, 260f, false, glyph)
        canvas.drawLine(-110f * d, 110f * d, tx, ty, glyph)
        head.rewind()
        head.moveTo(tx - arm, ty)
        head.lineTo(tx, ty)
        head.lineTo(tx, ty + arm)
        canvas.drawPath(head, glyph)
        canvas.restore()
    }

    override fun onTouchEvent(event: MotionEvent): Boolean {
        val inside = hypot(event.x - width / 2f, event.y - height / 2f) <= diskRadius * 1.15f
        when (event.actionMasked) {
            MotionEvent.ACTION_DOWN -> {
                if (!inside) return false
                down = true
                animatePress(1f)
            }
            MotionEvent.ACTION_MOVE -> if (down && !inside) {
                down = false
                animatePress(0f)
            }
            MotionEvent.ACTION_UP -> if (down) {
                down = false
                animatePress(0f)
                performHapticFeedback(HapticFeedbackConstants.VIRTUAL_KEY)
                performClick()
            }
            MotionEvent.ACTION_CANCEL -> {
                down = false
                animatePress(0f)
            }
        }
        return true
    }

    private fun animatePress(to: Float) {
        pressAnim?.cancel()
        pressAnim = ValueAnimator.ofFloat(press, to).apply {
            duration = 140
            addUpdateListener {
                press = it.animatedValue as Float
                invalidate()
            }
            start()
        }
    }

    private fun fade(color: Int, alpha: Float): Int =
        Color.argb((255 * alpha.coerceIn(0f, 1f)).roundToInt(), Color.red(color), Color.green(color), Color.blue(color))

    private fun mix(a: Int, b: Int, t: Float): Int = Color.rgb(
        (Color.red(a) + (Color.red(b) - Color.red(a)) * t).roundToInt(),
        (Color.green(a) + (Color.green(b) - Color.green(a)) * t).roundToInt(),
        (Color.blue(a) + (Color.blue(b) - Color.blue(a)) * t).roundToInt()
    )
}
