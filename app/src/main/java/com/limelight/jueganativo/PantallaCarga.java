package com.limelight.jueganativo;

import android.app.Activity;
import android.graphics.Color;
import android.graphics.Typeface;
import android.os.Handler;
import android.os.Looper;
import android.os.SystemClock;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.widget.FrameLayout;
import android.widget.LinearLayout;
import android.widget.ProgressBar;
import android.widget.TextView;
import android.widget.Toast;

import org.json.JSONObject;

import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.net.HttpURLConnection;
import java.net.URL;

/**
 * Pantalla de carga estilo consola: tapa el escritorio y el launcher mientras la PC prepara
 * el juego, muestra en qué paso va y se desvanece cuando el juego está en su pantalla de inicio.
 * La PC informa el paso en http://host:47912/estado (también pasa por el puente directo).
 */
public class PantallaCarga {
    private static final long MAX_ESPERA_MS = 25 * 60_000;
    private static final long SIN_JUEGO_MS = 2_500; // si en este tiempo no hay inicio en curso, no es un juego de Jueganativo

    private final Activity actividad;
    private final ViewGroup contenedor;
    private final String host;
    private final String titulo;
    private final Handler ui = new Handler(Looper.getMainLooper());

    private FrameLayout capa;
    private TextView mensaje;
    private volatile boolean activa;
    private volatile boolean visible = true;
    private long inicio;

    public PantallaCarga(Activity actividad, ViewGroup contenedor, String host, String titulo) {
        this.actividad = actividad;
        this.contenedor = contenedor;
        this.host = host;
        this.titulo = titulo;
    }

    private int dp(float v) {
        return (int) TypedValue.applyDimension(TypedValue.COMPLEX_UNIT_DIP, v,
                actividad.getResources().getDisplayMetrics());
    }

    public void mostrar() {
        if (activa || host == null) {
            return;
        }
        activa = true;
        inicio = SystemClock.elapsedRealtime();

        capa = new FrameLayout(actividad);
        capa.setBackgroundColor(0xFF0B0D11);
        capa.setClickable(true); // no dejar pasar toques al juego mientras carga
        capa.setFocusable(true);

        LinearLayout columna = new LinearLayout(actividad);
        columna.setOrientation(LinearLayout.VERTICAL);
        columna.setGravity(Gravity.CENTER_HORIZONTAL);

        TextView nombre = new TextView(actividad);
        nombre.setText(titulo);
        nombre.setTextColor(Color.WHITE);
        nombre.setTextSize(TypedValue.COMPLEX_UNIT_SP, 26);
        nombre.setTypeface(Typeface.create("sans-serif-medium", Typeface.NORMAL));
        nombre.setGravity(Gravity.CENTER);
        columna.addView(nombre);

        ProgressBar giro = new ProgressBar(actividad);
        giro.setIndeterminate(true);
        LinearLayout.LayoutParams gp = new LinearLayout.LayoutParams(dp(36), dp(36));
        gp.setMargins(0, dp(28), 0, dp(16));
        columna.addView(giro, gp);

        mensaje = new TextView(actividad);
        mensaje.setText("Preparando…");
        mensaje.setTextColor(0xFFA9B1C1);
        mensaje.setTextSize(TypedValue.COMPLEX_UNIT_SP, 15);
        mensaje.setGravity(Gravity.CENTER);
        columna.addView(mensaje);

        TextView marca = new TextView(actividad);
        marca.setText("Jueganativo");
        marca.setTextColor(0xFF4A5263);
        marca.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
        FrameLayout.LayoutParams mp = new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT,
                Gravity.BOTTOM | Gravity.CENTER_HORIZONTAL);
        mp.bottomMargin = dp(20);
        capa.addView(marca, mp);

        capa.addView(columna, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT, Gravity.CENTER));
        contenedor.addView(capa, new ViewGroup.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        new Thread(this::seguir, "PantallaCarga").start();
    }

    public void cerrar() {
        activa = false;
        ui.post(() -> {
            if (capa != null && capa.getParent() != null) {
                final View v = capa;
                v.animate().alpha(0f).setDuration(450).withEndAction(() -> {
                    if (v.getParent() != null) {
                        ((ViewGroup) v.getParent()).removeView(v);
                    }
                }).start();
            }
        });
    }

    private void seguir() {
        int fallos = 0;
        boolean vioInicio = false;
        while (activa) {
            long t = SystemClock.elapsedRealtime() - inicio;
            if (t > MAX_ESPERA_MS) {
                cerrar();
                return;
            }
            JSONObject e = consultar();
            if (e == null) {
                if (++fallos >= 4) {
                    cerrar(); // la PC no tiene Jueganativo PC o no se alcanza: no estorbar
                    return;
                }
            } else {
                fallos = 0;
                String fase = e.optString("fase", "inactivo");
                final String texto = e.optString("mensaje", "");
                switch (fase) {
                    case "listo":
                        cerrar();
                        return;
                    case "eligiendo": // hay que tocar el menú de perfiles en la pantalla de la PC
                        vioInicio = true;
                        if (visible) {
                            avisoCorto("Elige tu perfil en la pantalla");
                            ponerVisible(false);
                        }
                        break;
                    case "error":
                        avisoCorto(texto.isEmpty() ? "No se pudo abrir el juego" : texto);
                        cerrar();
                        return;
                    case "inactivo":
                        if (!vioInicio && t > SIN_JUEGO_MS) {
                            cerrar();
                            return;
                        }
                        break;
                    default:
                        vioInicio = true;
                        if (!visible) {
                            ponerVisible(true);
                        }
                        if (!texto.isEmpty()) {
                            ui.post(() -> {
                                if (mensaje != null) {
                                    mensaje.setText(texto);
                                }
                            });
                        }
                }
            }
            try {
                Thread.sleep(700);
            } catch (InterruptedException ex) {
                return;
            }
        }
    }

    private void ponerVisible(boolean v) {
        visible = v;
        ui.post(() -> {
            if (capa != null) {
                capa.setVisibility(v ? View.VISIBLE : View.GONE);
            }
        });
    }

    private void avisoCorto(String texto) {
        if (texto == null || texto.isEmpty()) {
            return;
        }
        ui.post(() -> Toast.makeText(actividad, texto, Toast.LENGTH_LONG).show());
    }

    private JSONObject consultar() {
        HttpURLConnection c = null;
        try {
            String h = host.contains(":") && !host.startsWith("[") ? "[" + host + "]" : host;
            c = (HttpURLConnection) new URL("http://" + h + ":47912/estado").openConnection();
            c.setConnectTimeout(1500);
            c.setReadTimeout(1500);
            c.setUseCaches(false);
            try (InputStream in = c.getInputStream()) {
                ByteArrayOutputStream b = new ByteArrayOutputStream();
                byte[] buf = new byte[1024];
                int n;
                while ((n = in.read(buf)) > 0) {
                    b.write(buf, 0, n);
                }
                return new JSONObject(b.toString("UTF-8"));
            }
        } catch (Exception e) {
            return null;
        } finally {
            if (c != null) {
                c.disconnect();
            }
        }
    }
}
