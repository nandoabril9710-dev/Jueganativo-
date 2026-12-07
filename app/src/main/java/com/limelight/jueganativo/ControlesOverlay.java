package com.limelight.jueganativo;

import android.annotation.SuppressLint;
import android.content.Context;
import android.graphics.Canvas;
import android.graphics.Paint;
import android.graphics.drawable.GradientDrawable;
import android.os.SystemClock;
import android.util.SparseArray;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.MotionEvent;
import android.view.View;
import android.widget.Button;
import android.widget.FrameLayout;
import android.widget.LinearLayout;

import com.limelight.nvstream.NvConnection;
import com.limelight.nvstream.input.KeyboardPacket;
import com.limelight.nvstream.input.MouseButtonPacket;

/**
 * Controles táctiles invisibles de Jueganativo (perfil DMO).
 *
 * Modo juego (por defecto):
 *  - Lado izquierdo: joystick flotante invisible. Donde pones el dedo nace el joystick;
 *    al arrastrar mantiene W/A/S/D (8 direcciones). Un toque corto sin arrastrar = clic.
 *  - Lado derecho: arrastrar gira la cámara (clic derecho + mover). Toque = clic,
 *    dos toques = doble clic, mantener = clic derecho. Dos dedos (pellizco) = zoom.
 *  - Ambos lados funcionan a la vez, como dos joysticks.
 *
 * Modo cursor: toda la pantalla vuelve al comportamiento normal de Moonlight
 * (útil para inventario, arrastrar objetos y menús).
 */
public class ControlesOverlay {
    private static final short VK_W = 0x57, VK_A = 0x41, VK_S = 0x53, VK_D = 0x44;
    private static final short VK_TAB = 0x09;

    // Ajustes de sensación
    private static final float LEFT_ZONE = 0.45f;        // fracción de ancho para el joystick
    private static final float SLOP_DP = 10f;            // movimiento mínimo para dejar de ser toque
    private static final float CAMERA_SLOP_DP = 6f;      // la cámara arranca antes para sentirse precisa
    private static final long HOVER_DELAY_MS = 35;       // el juego necesita "ver" el cursor antes del clic
    private static final float CAMERA_ANCHOR_Y = 0.30f;  // punto seguro donde se presiona el clic derecho
    private static final int CAMERA_RECENTER_X = 600;    // al alejarse tanto, se re-centra sin que lo notes
    private static final int CAMERA_RECENTER_Y = 280;
    private static final float PINCH_DEADBAND_DP = 15f;  // evita zoom accidental en un toque de dos dedos
    private static final float JOY_RADIUS_DP = 55f;      // radio del joystick flotante
    private static final float JOY_DEAD_FRACTION = 0.25f;
    private static final float CAMERA_SENSITIVITY = 1.8f;    // horizontal
    private static final float CAMERA_SENSITIVITY_Y = 1.0f;  // vertical más suave, como en juegos de celular
    private static final float EDGE_MARGIN_DP = 24f;         // bordes reservados al gesto "atrás" de Android
    private static final float ZOOM_FACTOR = 4f;
    private static final long TAP_MAX_MS = 350;
    private static final long LONG_PRESS_MS = 550;
    private static final long DOUBLE_TAP_MS = 300;
    private static final float DOUBLE_TAP_DP = 30f;

    private final Context context;
    private final NvConnection conn;
    private final FrameLayout parent;
    private final View streamView;
    private final Runnable toggleKeyboard;
    private final FrameLayout root;
    private final TouchLayer touchLayer;
    private boolean cursorMode;

    public ControlesOverlay(Context context, NvConnection conn, FrameLayout parent, View streamView,
                            Runnable toggleKeyboard) {
        this.context = context;
        this.conn = conn;
        this.parent = parent;
        this.streamView = streamView;
        this.toggleKeyboard = toggleKeyboard;
        this.root = new FrameLayout(context);
        this.touchLayer = new TouchLayer(context);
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
        touchLayer.releaseAll();
        root.setVisibility(View.GONE);
    }

    private float dp(float v) {
        return TypedValue.applyDimension(TypedValue.COMPLEX_UNIT_DIP, v,
                context.getResources().getDisplayMetrics());
    }

    private void key(short vk, boolean down) {
        conn.sendKeyboardInput(vk, down ? KeyboardPacket.KEY_DOWN : KeyboardPacket.KEY_UP, (byte) 0, (byte) 0);
    }

    private void build() {
        root.addView(touchLayer, new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.MATCH_PARENT, FrameLayout.LayoutParams.MATCH_PARENT));

        // Dos botones pequeños y discretos arriba: modo cursor y teclado
        LinearLayout top = new LinearLayout(context);
        top.setOrientation(LinearLayout.HORIZONTAL);
        final Button modo = pill("Cursor");
        Button teclado = pill("Teclado");
        modo.setOnClickListener(v -> {
            cursorMode = !cursorMode;
            touchLayer.releaseAll();
            modo.setText(cursorMode ? "Juego" : "Cursor");
            modo.setAlpha(cursorMode ? 0.95f : 0.55f);
        });
        teclado.setOnClickListener(v -> toggleKeyboard.run());
        for (Button b : new Button[]{modo, teclado}) {
            LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                    LinearLayout.LayoutParams.WRAP_CONTENT, (int) dp(34));
            lp.setMargins((int) dp(4), 0, (int) dp(4), 0);
            top.addView(b, lp);
        }
        FrameLayout.LayoutParams tlp = new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.WRAP_CONTENT, FrameLayout.LayoutParams.WRAP_CONTENT,
                Gravity.TOP | Gravity.CENTER_HORIZONTAL);
        tlp.setMargins(0, (int) dp(6), 0, 0);
        root.addView(top, tlp);
    }

    private Button pill(String texto) {
        Button b = new Button(context);
        b.setText(texto);
        b.setTextColor(0xFFE8EAF0);
        b.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
        b.setAllCaps(false);
        b.setPadding((int) dp(12), 0, (int) dp(12), 0);
        b.setMinWidth(0);
        b.setMinHeight(0);
        b.setMinimumWidth(0);
        b.setMinimumHeight(0);
        b.setAlpha(0.55f);
        GradientDrawable bg = new GradientDrawable();
        bg.setCornerRadius(dp(17));
        bg.setColor(0x990F1115);
        bg.setStroke((int) dp(1), 0x66FFFFFF);
        b.setBackground(bg);
        b.setStateListAnimator(null);
        return b;
    }

    // ---------------------------------------------------------------------------------------

    private static final int ROLE_MOVE = 1, ROLE_CAMERA = 2, ROLE_ZOOM = 3, ROLE_IGNORE = 4;

    private static class Ptr {
        int role;
        float downX, downY, lastX, lastY, originX, originY;
        long downTime;
        boolean active;       // ya pasó de "toque" a arrastre
        boolean rightDown;    // tiene el clic derecho presionado (cámara o mantener)
        boolean pending;      // esperando para presionar el clic derecho de la cámara
        boolean gone;         // el dedo ya se levantó
        float accX, accY;     // movimiento de cámara acumulado mientras espera
        float camOffX, camOffY;
    }

    /** Capa invisible de pantalla completa que interpreta los dedos. */
    private class TouchLayer extends View {
        private final SparseArray<Ptr> ptrs = new SparseArray<>();
        private final Paint ring = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final Paint knob = new Paint(Paint.ANTI_ALIAS_FLAG);
        private boolean w, a, s, d;
        private float knobX, knobY;
        private long lastTapTime;
        private float lastTapX, lastTapY;
        private float lastPinchDist;
        private float pinchStartDist;
        private boolean pinchZooming;
        private long pinchStartTime;

        TouchLayer(Context c) {
            super(c);
            ring.setStyle(Paint.Style.STROKE);
            ring.setStrokeWidth(dp(2));
            ring.setColor(0x55FFFFFF);
            knob.setColor(0x554CC2FF);
        }

        // ---- envío al PC ----

        private void sendPosition(float x, float y) {
            float sx = x - streamView.getX();
            float sy = y - streamView.getY();
            int vw = Math.max(1, streamView.getWidth());
            int vh = Math.max(1, streamView.getHeight());
            sx = Math.min(Math.max(sx, 0), vw);
            sy = Math.min(Math.max(sy, 0), vh);
            conn.sendMousePosition((short) sx, (short) sy, (short) vw, (short) vh);
        }

        private void click(float x, float y) {
            long now = SystemClock.uptimeMillis();
            boolean isDouble = now - lastTapTime < DOUBLE_TAP_MS &&
                    Math.hypot(x - lastTapX, y - lastTapY) < dp(DOUBLE_TAP_DP);
            // En el doble clic no movemos el cursor para que Windows lo reconozca
            if (!isDouble) {
                sendPosition(x, y);
            }
            // Pequeña espera para que el juego registre el cursor encima del objetivo:
            // así un solo toque selecciona/acciona a la primera.
            postDelayed(() -> {
                conn.sendMouseButtonDown(MouseButtonPacket.BUTTON_LEFT);
                postDelayed(() -> conn.sendMouseButtonUp(MouseButtonPacket.BUTTON_LEFT), 45);
            }, isDouble ? 0 : HOVER_DELAY_MS);
            lastTapTime = isDouble ? 0 : now;
            lastTapX = x;
            lastTapY = y;
        }

        private void setKeys(boolean nw, boolean na, boolean ns, boolean nd) {
            if (nw != w) { key(VK_W, nw); w = nw; }
            if (na != a) { key(VK_A, na); a = na; }
            if (ns != s) { key(VK_S, ns); s = ns; }
            if (nd != d) { key(VK_D, nd); d = nd; }
        }

        void releaseAll() {
            setKeys(false, false, false, false);
            for (int i = 0; i < ptrs.size(); i++) {
                Ptr p = ptrs.valueAt(i);
                p.gone = true;
                if (p.rightDown) {
                    conn.sendMouseButtonUp(MouseButtonPacket.BUTTON_RIGHT);
                    p.rightDown = false;
                }
            }
            ptrs.clear();
            removeCallbacks(longPress);
            invalidate();
        }

        // ---- mantener presionado en el lado derecho = clic derecho ----

        private int longPressId = -1;
        private final Runnable longPress = () -> {
            Ptr p = ptrs.get(longPressId);
            if (p != null && p.role == ROLE_CAMERA && !p.active && !p.rightDown) {
                sendPosition(p.downX, p.downY);
                p.active = true; // ya no es un toque
                p.rightDown = true;
                postDelayed(() -> conn.sendMouseButtonDown(MouseButtonPacket.BUTTON_RIGHT), HOVER_DELAY_MS);
            }
        };

        /** Mueve el cursor a un punto seguro y luego presiona el clic derecho para girar. */
        private void startCamera(final Ptr p) {
            float ax = streamView.getX() + streamView.getWidth() * 0.5f;
            float ay = streamView.getY() + streamView.getHeight() * CAMERA_ANCHOR_Y;
            sendPosition(ax, ay);
            p.pending = true;
            p.camOffX = p.camOffY = 0;
            postDelayed(() -> {
                if (p.gone || !p.pending) return;
                p.pending = false;
                conn.sendMouseButtonDown(MouseButtonPacket.BUTTON_RIGHT);
                p.rightDown = true;
                sendCameraMove(p, p.accX, p.accY);
                p.accX = p.accY = 0;
            }, HOVER_DELAY_MS);
        }

        private void sendCameraMove(Ptr p, float fx, float fy) {
            short mx = (short) fx, my = (short) fy;
            if (mx == 0 && my == 0) return;
            conn.sendMouseMove(mx, my);
            p.camOffX += mx;
            p.camOffY += my;
            // Si el cursor se aleja mucho llegaría al borde de la pantalla y la cámara se trabaría:
            // soltamos, volvemos al centro y seguimos, todo en unos milisegundos.
            if (Math.abs(p.camOffX) > CAMERA_RECENTER_X || Math.abs(p.camOffY) > CAMERA_RECENTER_Y) {
                conn.sendMouseButtonUp(MouseButtonPacket.BUTTON_RIGHT);
                p.rightDown = false;
                startCamera(p);
            }
        }

        private Ptr findRole(int role) {
            for (int i = 0; i < ptrs.size(); i++) {
                if (ptrs.valueAt(i).role == role) return ptrs.valueAt(i);
            }
            return null;
        }

        private float pinchDistance() {
            Ptr first = null, second = null;
            for (int i = 0; i < ptrs.size(); i++) {
                Ptr p = ptrs.valueAt(i);
                if (p.role == ROLE_ZOOM) {
                    if (first == null) first = p; else { second = p; break; }
                }
            }
            if (first == null || second == null) return -1;
            return (float) Math.hypot(first.lastX - second.lastX, first.lastY - second.lastY);
        }

        @SuppressLint("ClickableViewAccessibility")
        @Override
        public boolean onTouchEvent(MotionEvent e) {
            if (cursorMode) {
                return false; // deja pasar todo al cursor normal de Moonlight
            }

            int action = e.getActionMasked();
            switch (action) {
                case MotionEvent.ACTION_DOWN:
                case MotionEvent.ACTION_POINTER_DOWN: {
                    int idx = e.getActionIndex();
                    Ptr p = new Ptr();
                    p.downX = p.lastX = p.originX = e.getX(idx);
                    p.downY = p.lastY = p.originY = e.getY(idx);
                    p.downTime = SystemClock.uptimeMillis();

                    boolean leftSide = p.downX < getWidth() * LEFT_ZONE;
                    boolean onEdge = p.downX < dp(EDGE_MARGIN_DP) || p.downX > getWidth() - dp(EDGE_MARGIN_DP);
                    if (onEdge) {
                        p.role = ROLE_IGNORE;
                    } else if (leftSide && findRole(ROLE_MOVE) == null) {
                        p.role = ROLE_MOVE;
                    } else {
                        Ptr cam = findRole(ROLE_CAMERA);
                        if (!leftSide && cam != null) {
                            // Segundo dedo en el lado derecho: pellizco para zoom
                            if (cam.rightDown) {
                                conn.sendMouseButtonUp(MouseButtonPacket.BUTTON_RIGHT);
                                cam.rightDown = false;
                            }
                            cam.pending = false;
                            cam.role = ROLE_ZOOM;
                            p.role = ROLE_ZOOM;
                            removeCallbacks(longPress);
                        } else if (leftSide) {
                            p.role = ROLE_IGNORE;
                        } else {
                            p.role = ROLE_CAMERA;
                            longPressId = e.getPointerId(idx);
                            removeCallbacks(longPress);
                            postDelayed(longPress, LONG_PRESS_MS);
                        }
                    }
                    ptrs.put(e.getPointerId(idx), p);
                    if (p.role == ROLE_ZOOM) {
                        lastPinchDist = pinchStartDist = pinchDistance();
                        pinchZooming = false;
                        pinchStartTime = SystemClock.uptimeMillis();
                    }
                    return true;
                }

                case MotionEvent.ACTION_MOVE: {
                    boolean zoomMoved = false;
                    for (int i = 0; i < e.getPointerCount(); i++) {
                        Ptr p = ptrs.get(e.getPointerId(i));
                        if (p == null) continue;
                        float x = e.getX(i), y = e.getY(i);
                        float slop = dp(SLOP_DP);

                        if (p.role == ROLE_MOVE) {
                            float dx = x - p.originX, dy = y - p.originY;
                            float dist = (float) Math.hypot(dx, dy);
                            if (!p.active && Math.hypot(x - p.downX, y - p.downY) > slop) {
                                p.active = true;
                            }
                            if (p.active) {
                                float max = dp(JOY_RADIUS_DP);
                                if (dist > max) {
                                    // Joystick flotante: el centro sigue al dedo
                                    p.originX = x - dx / dist * max;
                                    p.originY = y - dy / dist * max;
                                    dx = x - p.originX;
                                    dy = y - p.originY;
                                    dist = max;
                                }
                                boolean nw = false, na = false, ns = false, nd = false;
                                if (dist > max * JOY_DEAD_FRACTION) {
                                    double ang = Math.toDegrees(Math.atan2(-dy, dx));
                                    if (ang < 0) ang += 360;
                                    nd = ang < 67.5 || ang > 292.5;
                                    nw = ang > 22.5 && ang < 157.5;
                                    na = ang > 112.5 && ang < 247.5;
                                    ns = ang > 202.5 && ang < 337.5;
                                }
                                setKeys(nw, na, ns, nd);
                                knobX = x;
                                knobY = y;
                                invalidate();
                            }
                        } else if (p.role == ROLE_CAMERA) {
                            if (!p.active && Math.hypot(x - p.downX, y - p.downY) > dp(CAMERA_SLOP_DP)) {
                                p.active = true;
                                removeCallbacks(longPress);
                                // Incluye el tramo inicial para que no se "pierda" el comienzo del giro
                                p.accX = (x - p.downX) * CAMERA_SENSITIVITY;
                                p.accY = (y - p.downY) * CAMERA_SENSITIVITY_Y;
                                startCamera(p);
                            } else if (p.active) {
                                float fx = (x - p.lastX) * CAMERA_SENSITIVITY;
                                float fy = (y - p.lastY) * CAMERA_SENSITIVITY_Y;
                                if (p.pending) {
                                    p.accX += fx;
                                    p.accY += fy;
                                } else if (p.rightDown) {
                                    sendCameraMove(p, fx, fy);
                                }
                            }
                        } else if (p.role == ROLE_ZOOM) {
                            zoomMoved = true;
                        }
                        p.lastX = x;
                        p.lastY = y;
                    }
                    if (zoomMoved) {
                        float dist = pinchDistance();
                        if (!pinchZooming && dist > 0 && Math.abs(dist - pinchStartDist) > dp(PINCH_DEADBAND_DP)) {
                            pinchZooming = true;
                            lastPinchDist = dist;
                        }
                        if (pinchZooming && dist > 0 && lastPinchDist > 0) {
                            float delta = dist - lastPinchDist;
                            if (Math.abs(delta) >= 1) {
                                conn.sendMouseHighResScroll((short) (delta * ZOOM_FACTOR));
                                lastPinchDist = dist;
                            }
                        } else {
                            lastPinchDist = dist;
                        }
                    }
                    return true;
                }

                case MotionEvent.ACTION_UP:
                case MotionEvent.ACTION_POINTER_UP: {
                    int idx = e.getActionIndex();
                    int id = e.getPointerId(idx);
                    Ptr p = ptrs.get(id);
                    ptrs.remove(id);
                    if (p == null) return true;
                    p.gone = true;
                    long held = SystemClock.uptimeMillis() - p.downTime;

                    if (p.role == ROLE_MOVE) {
                        setKeys(false, false, false, false);
                        if (!p.active && held < TAP_MAX_MS) {
                            click(p.downX, p.downY);
                        }
                        invalidate();
                    } else if (p.role == ROLE_CAMERA) {
                        removeCallbacks(longPress);
                        if (p.rightDown) {
                            conn.sendMouseButtonUp(MouseButtonPacket.BUTTON_RIGHT);
                        } else if (p.pending) {
                            p.pending = false; // aún no presionaba: no hay nada que soltar
                        } else if (!p.active) {
                            click(p.downX, p.downY);
                        }
                    } else if (p.role == ROLE_ZOOM) {
                        // Toque rápido con dos dedos sin pellizcar = Tab (seleccionar monstruo cercano)
                        if (!pinchZooming && SystemClock.uptimeMillis() - pinchStartTime < 300) {
                            key(VK_TAB, true);
                            postDelayed(() -> key(VK_TAB, false), 40);
                            performHapticFeedback(android.view.HapticFeedbackConstants.VIRTUAL_KEY);
                        }
                        pinchZooming = true; // evita disparar Tab otra vez con el segundo dedo
                        // El dedo que queda no gira la cámara hasta levantarse
                        for (int i = 0; i < ptrs.size(); i++) {
                            if (ptrs.valueAt(i).role == ROLE_ZOOM) ptrs.valueAt(i).role = ROLE_IGNORE;
                        }
                    }
                    return true;
                }

                case MotionEvent.ACTION_CANCEL:
                    releaseAll();
                    return true;
            }
            return true;
        }

        @Override
        protected void onDraw(Canvas c) {
            // Indicador muy sutil del joystick solo mientras se usa
            Ptr move = findRole(ROLE_MOVE);
            if (move != null && move.active) {
                c.drawCircle(move.originX, move.originY, dp(JOY_RADIUS_DP), ring);
                c.drawCircle(knobX, knobY, dp(18), knob);
            }
        }
    }
}
