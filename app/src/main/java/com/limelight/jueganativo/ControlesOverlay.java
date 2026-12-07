package com.limelight.jueganativo;

import android.annotation.SuppressLint;
import android.content.Context;
import android.graphics.Canvas;
import android.graphics.Color;
import android.graphics.Paint;
import android.graphics.drawable.GradientDrawable;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.MotionEvent;
import android.view.View;
import android.widget.Button;
import android.widget.FrameLayout;
import android.widget.LinearLayout;

import com.limelight.nvstream.NvConnection;
import com.limelight.nvstream.input.KeyboardPacket;

/**
 * Controles táctiles de Jueganativo (perfil inicial para DMO):
 * joystick WASD abajo a la izquierda, habilidades 1-4 abajo a la derecha,
 * zoom (+/-) y teclado arriba a la derecha.
 */
public class ControlesOverlay {
    // Códigos de tecla virtual de Windows
    private static final short VK_W = 0x57, VK_A = 0x41, VK_S = 0x53, VK_D = 0x44;
    private static final short VK_1 = 0x31;
    private static final float CAMERA_SENSITIVITY = 1.6f;

    // true mientras un dedo sostiene el joystick: el otro dedo controla la cámara
    private static volatile boolean joystickActive;

    public static boolean isJoystickActive() {
        return joystickActive;
    }

    private final Context context;
    private final NvConnection conn;
    private final FrameLayout parent;
    private final Runnable toggleKeyboard;
    private final FrameLayout root;

    public ControlesOverlay(Context context, NvConnection conn, FrameLayout parent, Runnable toggleKeyboard) {
        this.context = context;
        this.conn = conn;
        this.parent = parent;
        this.toggleKeyboard = toggleKeyboard;
        this.root = new FrameLayout(context);
        build();
    }

    public void show() {
        if (root.getParent() == null) {
            parent.addView(root, new FrameLayout.LayoutParams(
                    FrameLayout.LayoutParams.MATCH_PARENT, FrameLayout.LayoutParams.MATCH_PARENT));
        }
        root.setVisibility(View.VISIBLE);
    }

    public void hide() {
        root.setVisibility(View.GONE);
    }

    private int dp(float v) {
        return (int) TypedValue.applyDimension(TypedValue.COMPLEX_UNIT_DIP, v,
                context.getResources().getDisplayMetrics());
    }

    private void key(short vk, boolean down) {
        conn.sendKeyboardInput(vk, down ? KeyboardPacket.KEY_DOWN : KeyboardPacket.KEY_UP, (byte) 0, (byte) 0);
    }

    private void build() {
        // El FrameLayout raíz no debe robar toques: solo sus hijos los reciben.
        root.setClickable(false);
        root.setFocusable(false);

        // Joystick WASD
        Joystick joystick = new Joystick(context);
        FrameLayout.LayoutParams jlp = new FrameLayout.LayoutParams(dp(150), dp(150), Gravity.BOTTOM | Gravity.START);
        jlp.setMargins(dp(24), 0, 0, dp(20));
        root.addView(joystick, jlp);

        // Pad de cámara (girar estando quieto)
        CameraPad pad = new CameraPad(context);
        FrameLayout.LayoutParams plp = new FrameLayout.LayoutParams(dp(130), dp(130), Gravity.END | Gravity.CENTER_VERTICAL);
        plp.setMargins(0, 0, dp(28), dp(30));
        root.addView(pad, plp);

        // Habilidades 1-4
        LinearLayout skills = new LinearLayout(context);
        skills.setOrientation(LinearLayout.HORIZONTAL);
        for (int i = 0; i < 4; i++) {
            final short vk = (short) (VK_1 + i);
            Button b = boton(String.valueOf(i + 1), 0xFFFF9F43, dp(56));
            holdKey(b, vk);
            LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(dp(56), dp(56));
            lp.setMargins(dp(5), 0, dp(5), 0);
            skills.addView(b, lp);
        }
        FrameLayout.LayoutParams slp = new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.WRAP_CONTENT, FrameLayout.LayoutParams.WRAP_CONTENT, Gravity.BOTTOM | Gravity.END);
        slp.setMargins(0, 0, dp(20), dp(20));
        root.addView(skills, slp);

        // Zoom y teclado arriba a la derecha
        LinearLayout top = new LinearLayout(context);
        top.setOrientation(LinearLayout.HORIZONTAL);
        Button zoomIn = boton("+", 0xFF4CC2FF, dp(46));
        Button zoomOut = boton("−", 0xFF4CC2FF, dp(46));
        Button teclado = boton("⌨", 0xFFB4BCCB, dp(46));
        repeatScroll(zoomIn, (short) 120);
        repeatScroll(zoomOut, (short) -120);
        teclado.setOnClickListener(v -> toggleKeyboard.run());
        for (Button b : new Button[]{zoomOut, zoomIn, teclado}) {
            LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(dp(46), dp(46));
            lp.setMargins(dp(4), 0, dp(4), 0);
            top.addView(b, lp);
        }
        FrameLayout.LayoutParams tlp = new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.WRAP_CONTENT, FrameLayout.LayoutParams.WRAP_CONTENT, Gravity.TOP | Gravity.END);
        tlp.setMargins(0, dp(12), dp(16), 0);
        root.addView(top, tlp);
    }

    private Button boton(String texto, int color, int size) {
        Button b = new Button(context);
        b.setText(texto);
        b.setTextColor(color);
        b.setTextSize(TypedValue.COMPLEX_UNIT_SP, 18);
        b.setPadding(0, 0, 0, 0);
        b.setMinWidth(0);
        b.setMinHeight(0);
        b.setMinimumWidth(0);
        b.setMinimumHeight(0);
        b.setAllCaps(false);
        b.setAlpha(0.8f);
        GradientDrawable bg = new GradientDrawable();
        bg.setShape(GradientDrawable.OVAL);
        bg.setColor(0xB30F1115);
        bg.setStroke(dp(2), color);
        b.setBackground(bg);
        b.setStateListAnimator(null);
        return b;
    }

    @SuppressLint("ClickableViewAccessibility")
    private void holdKey(View v, short vk) {
        v.setOnTouchListener((view, e) -> {
            switch (e.getActionMasked()) {
                case MotionEvent.ACTION_DOWN:
                    view.setAlpha(1f);
                    key(vk, true);
                    return true;
                case MotionEvent.ACTION_UP:
                case MotionEvent.ACTION_CANCEL:
                    view.setAlpha(0.8f);
                    key(vk, false);
                    return true;
            }
            return true;
        });
    }

    @SuppressLint("ClickableViewAccessibility")
    private void repeatScroll(View v, short amount) {
        final Runnable[] repeat = new Runnable[1];
        repeat[0] = () -> {
            conn.sendMouseHighResScroll(amount);
            v.postDelayed(repeat[0], 120);
        };
        v.setOnTouchListener((view, e) -> {
            switch (e.getActionMasked()) {
                case MotionEvent.ACTION_DOWN:
                    view.setAlpha(1f);
                    repeat[0].run();
                    return true;
                case MotionEvent.ACTION_UP:
                case MotionEvent.ACTION_CANCEL:
                    view.setAlpha(0.8f);
                    view.removeCallbacks(repeat[0]);
                    return true;
            }
            return true;
        });
    }

    /** Joystick de 8 direcciones que mantiene presionadas W, A, S y D. */
    private class Joystick extends View {
        private final Paint base = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final Paint ring = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final Paint knob = new Paint(Paint.ANTI_ALIAS_FLAG);
        private float kx, ky;
        private boolean w, a, s, d;

        Joystick(Context c) {
            super(c);
            base.setColor(0x660F1115);
            ring.setColor(0xAAFFFFFF);
            ring.setStyle(Paint.Style.STROKE);
            ring.setStrokeWidth(dp(2));
            knob.setColor(0xCC4CC2FF);
        }

        @Override
        protected void onSizeChanged(int wi, int he, int ow, int oh) {
            kx = wi / 2f;
            ky = he / 2f;
        }

        @Override
        protected void onDraw(Canvas c) {
            float cx = getWidth() / 2f, cy = getHeight() / 2f, r = Math.min(cx, cy) - dp(2);
            c.drawCircle(cx, cy, r, base);
            c.drawCircle(cx, cy, r, ring);
            c.drawCircle(kx, ky, r * 0.4f, knob);
        }

        @SuppressLint("ClickableViewAccessibility")
        @Override
        public boolean onTouchEvent(MotionEvent e) {
            float cx = getWidth() / 2f, cy = getHeight() / 2f, r = Math.min(cx, cy);
            switch (e.getActionMasked()) {
                case MotionEvent.ACTION_DOWN:
                case MotionEvent.ACTION_MOVE: {
                    joystickActive = true;
                    float dx = e.getX() - cx, dy = e.getY() - cy;
                    float dist = (float) Math.hypot(dx, dy);
                    float max = r * 0.6f;
                    if (dist > max) {
                        dx = dx / dist * max;
                        dy = dy / dist * max;
                    }
                    kx = cx + dx;
                    ky = cy + dy;
                    float dead = r * 0.2f;
                    boolean nw = false, na = false, ns = false, nd = false;
                    if (dist > dead) {
                        double ang = Math.toDegrees(Math.atan2(-dy, dx)); // 0 = derecha, 90 = arriba
                        if (ang < 0) ang += 360;
                        // 8 sectores de 45°: cada dirección cubre 67.5° para permitir diagonales
                        nd = ang < 67.5 || ang > 292.5;
                        nw = ang > 22.5 && ang < 157.5;
                        na = ang > 112.5 && ang < 247.5;
                        ns = ang > 202.5 && ang < 337.5;
                    }
                    setKeys(nw, na, ns, nd);
                    invalidate();
                    return true;
                }
                case MotionEvent.ACTION_UP:
                case MotionEvent.ACTION_CANCEL:
                    joystickActive = false;
                    kx = cx;
                    ky = cy;
                    setKeys(false, false, false, false);
                    invalidate();
                    return true;
            }
            return true;
        }

        private void setKeys(boolean nw, boolean na, boolean ns, boolean nd) {
            if (nw != w) { key(VK_W, nw); w = nw; }
            if (na != a) { key(VK_A, na); a = na; }
            if (ns != s) { key(VK_S, ns); s = ns; }
            if (nd != d) { key(VK_D, nd); d = nd; }
        }
    }

    /** Pad de cámara: arrastrar mantiene el clic derecho y mueve el mouse. */
    private class CameraPad extends View {
        private final Paint base = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final Paint ring = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final Paint text = new Paint(Paint.ANTI_ALIAS_FLAG);
        private float lastX, lastY;
        private boolean pressed;

        CameraPad(Context c) {
            super(c);
            base.setColor(0x400F1115);
            ring.setColor(0x99FFFFFF);
            ring.setStyle(Paint.Style.STROKE);
            ring.setStrokeWidth(dp(2));
            ring.setPathEffect(new android.graphics.DashPathEffect(new float[]{dp(6), dp(6)}, 0));
            text.setColor(0xCCFFFFFF);
            text.setTextAlign(Paint.Align.CENTER);
            text.setTextSize(dp(13));
        }

        @Override
        protected void onDraw(Canvas c) {
            float cx = getWidth() / 2f, cy = getHeight() / 2f, r = Math.min(cx, cy) - dp(2);
            base.setColor(pressed ? 0x804CC2FF : 0x400F1115);
            c.drawCircle(cx, cy, r, base);
            c.drawCircle(cx, cy, r, ring);
            c.drawText("CÁMARA", cx, cy + dp(5), text);
        }

        @SuppressLint("ClickableViewAccessibility")
        @Override
        public boolean onTouchEvent(MotionEvent e) {
            switch (e.getActionMasked()) {
                case MotionEvent.ACTION_DOWN:
                    lastX = e.getX();
                    lastY = e.getY();
                    pressed = true;
                    conn.sendMouseButtonDown(com.limelight.nvstream.input.MouseButtonPacket.BUTTON_RIGHT);
                    invalidate();
                    return true;
                case MotionEvent.ACTION_MOVE:
                    conn.sendMouseMove((short) ((e.getX() - lastX) * CAMERA_SENSITIVITY),
                            (short) ((e.getY() - lastY) * CAMERA_SENSITIVITY));
                    lastX = e.getX();
                    lastY = e.getY();
                    return true;
                case MotionEvent.ACTION_UP:
                case MotionEvent.ACTION_CANCEL:
                    pressed = false;
                    conn.sendMouseButtonUp(com.limelight.nvstream.input.MouseButtonPacket.BUTTON_RIGHT);
                    invalidate();
                    return true;
            }
            return true;
        }
    }
}
