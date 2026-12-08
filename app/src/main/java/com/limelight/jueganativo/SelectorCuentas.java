package com.limelight.jueganativo;

import android.app.Activity;
import android.app.AlertDialog;
import android.app.ProgressDialog;
import android.content.Context;
import android.content.SharedPreferences;
import android.os.Handler;
import android.os.Looper;
import android.text.InputType;
import android.util.Base64;
import android.util.TypedValue;
import android.widget.EditText;
import android.widget.LinearLayout;
import android.widget.Toast;

import org.json.JSONArray;
import org.json.JSONObject;

import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.SecureRandom;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;

import javax.crypto.Cipher;
import javax.crypto.spec.GCMParameterSpec;
import javax.crypto.spec.SecretKeySpec;

/**
 * Menú de cuentas en el celular: al tocar un juego que pide ID y contraseña (p. ej. Digimon
 * Masters), antes de abrir la transmisión se elige la cuenta aquí, sin tocar pantallas de la PC.
 * La PC guarda la elección y entra sola al juego con esa cuenta.
 *
 * Los mensajes van cifrados con la clave de vinculación (AES-GCM). Las contraseñas no se guardan
 * en el celular: se envían una sola vez a la PC, que las guarda protegidas por Windows.
 */
public final class SelectorCuentas {
    private static final String CONTEXTO = "jueganativo-cuentas-v1";
    private static final int ESPERA_MS = 3500;

    private SelectorCuentas() {}

    /** Respuesta de la PC. */
    private static final class Respuesta {
        boolean ok, login, abierto;
        String error = "";
        final List<String> perfiles = new ArrayList<>();
    }

    private interface AlTerminar {
        void listo(Respuesta r);
    }

    /**
     * Muestra el menú de cuentas si el juego lo necesita y luego llama a {@code iniciar}.
     * Si la PC no tiene cuentas para ese juego, no responde o el juego ya está abierto,
     * inicia directo (como antes).
     */
    public static void antesDeIniciar(Activity a, String host, String app, Runnable iniciar) {
        antesDeIniciar(a, host, app, iniciar, null);
    }

    /** Igual, con una acción si el jugador cancela el menú (p. ej. cerrar el acceso directo). */
    public static void antesDeIniciar(final Activity a, final String host, final String app, final Runnable iniciar,
                                      final Runnable cancelar) {
        final Runnable alCancelar = cancelar != null ? cancelar : () -> {};
        final String clave = claveVinculo(a);
        if (clave == null || host == null || app == null || esEscritorio(app)) {
            iniciar.run();
            return;
        }
        final ProgressDialog espera = ProgressDialog.show(a, null, "Conectando con la PC…", true, false);
        enviar(a, host, clave, pedido("listar", app), r -> {
            cerrarSeguro(espera);
            if (r == null || !r.ok) {
                sinRespuesta(a, host, app, r, iniciar, alCancelar);
            } else if (!r.login || r.abierto) {
                iniciar.run();
            } else {
                mostrarMenu(a, host, clave, app, r.perfiles, iniciar, alCancelar);
            }
        });
    }

    /** La PC no contestó: no abrir el juego a ciegas (quedaría esperando en la pantalla de la PC). */
    private static void sinRespuesta(final Activity a, final String host, final String app, Respuesta r,
                                     final Runnable iniciar, final Runnable cancelar) {
        if (a.isFinishing()) {
            return;
        }
        String detalle = r != null && !r.error.isEmpty() ? r.error
                : "No pude hablar con Jueganativo en la PC para elegir tu cuenta.\n\n"
                + "Revisa que la PC esté encendida y con Jueganativo abierto, y vuelve a intentar.";
        new AlertDialog.Builder(a)
                .setTitle(app)
                .setMessage(detalle)
                .setPositiveButton("Reintentar", (d, i) -> antesDeIniciar(a, host, app, iniciar, cancelar))
                .setNeutralButton("Abrir igual", (d, i) -> iniciar.run())
                .setNegativeButton("Cancelar", (d, i) -> cancelar.run())
                .setOnCancelListener(d -> cancelar.run())
                .show();
    }

    private static void mostrarMenu(final Activity a, final String host, final String clave, final String app,
                                    final List<String> perfiles, final Runnable iniciar, final Runnable cancelar) {
        if (a.isFinishing()) {
            return;
        }
        final List<String> opciones = new ArrayList<>();
        for (String p : perfiles) {
            opciones.add("👤  " + p);
        }
        final int nuevo = opciones.size();
        opciones.add("🆕  Nuevo jugador (escribir el ID en el juego)");
        final int agregar = opciones.size();
        opciones.add("➕  Agregar cuenta");
        final int quitar = perfiles.isEmpty() ? -1 : opciones.size();
        if (quitar >= 0) {
            opciones.add("🗑  Quitar una cuenta");
        }

        new AlertDialog.Builder(a)
                .setTitle(perfiles.isEmpty() ? "¿Con qué cuenta vas a jugar " + app + "?" : "Elige tu cuenta — " + app)
                .setItems(opciones.toArray(new String[0]), (d, i) -> {
                    if (i < nuevo) {
                        elegir(a, host, clave, app, "perfil", perfiles.get(i), iniciar);
                    } else if (i == nuevo) {
                        elegir(a, host, clave, app, "nuevo", null, iniciar);
                    } else if (i == agregar) {
                        formularioAgregar(a, host, clave, app, perfiles, iniciar, cancelar);
                    } else if (i == quitar) {
                        elegirParaQuitar(a, host, clave, app, perfiles, iniciar, cancelar);
                    }
                })
                .setNegativeButton("Cancelar", (d, i) -> cancelar.run())
                .setOnCancelListener(d -> cancelar.run())
                .show();
    }

    private static void elegir(Activity a, String host, String clave, String app, String tipo, String perfil, Runnable iniciar) {
        try {
            JSONObject p = pedido("elegir", app);
            p.put("tipo", tipo);
            if (perfil != null) {
                p.put("perfil", perfil);
            }
            enviarYSeguir(a, host, clave, p, "Preparando tu cuenta…", r -> iniciar.run());
        } catch (Exception e) {
            aviso(a, "No se pudo elegir la cuenta");
        }
    }

    private static void formularioAgregar(final Activity a, final String host, final String clave, final String app,
                                          final List<String> perfiles, final Runnable iniciar, final Runnable cancelar) {
        final Runnable volver = () -> mostrarMenu(a, host, clave, app, perfiles, iniciar, cancelar);
        LinearLayout caja = new LinearLayout(a);
        caja.setOrientation(LinearLayout.VERTICAL);
        int m = dp(a, 20);
        caja.setPadding(m, dp(a, 8), m, 0);

        final EditText nombre = campo(a, "Nombre para mostrar (ej. Nando)", InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_FLAG_CAP_WORDS);
        final EditText usuario = campo(a, "ID de la cuenta del juego", InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_VISIBLE_PASSWORD);
        final EditText contra = campo(a, "Contraseña", InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_PASSWORD);
        caja.addView(nombre);
        caja.addView(usuario);
        caja.addView(contra);

        final AlertDialog d = new AlertDialog.Builder(a)
                .setTitle("Agregar cuenta")
                .setMessage("La contraseña se guarda solo en tu PC, protegida por Windows.")
                .setView(caja)
                .setPositiveButton("Guardar y jugar", null)
                .setNegativeButton("Atrás", (x, y) -> volver.run())
                .setOnCancelListener(x -> volver.run())
                .create();
        d.setOnShowListener(x -> d.getButton(AlertDialog.BUTTON_POSITIVE).setOnClickListener(v -> {
            String u = usuario.getText().toString().trim();
            String c = contra.getText().toString();
            if (u.isEmpty() || c.isEmpty()) {
                aviso(a, "Escribe el ID y la contraseña");
                return;
            }
            String n = nombre.getText().toString().trim();
            try {
                JSONObject p = pedido("agregar", app);
                p.put("perfil", n.isEmpty() ? u : n);
                p.put("usuario", u);
                p.put("clave", c);
                d.dismiss();
                enviarYSeguir(a, host, clave, p, "Guardando la cuenta en la PC…", r -> iniciar.run());
            } catch (Exception e) {
                aviso(a, "No se pudo guardar la cuenta");
            }
        }));
        d.show();
    }

    private static void elegirParaQuitar(final Activity a, final String host, final String clave, final String app,
                                         final List<String> perfiles, final Runnable iniciar, final Runnable cancelar) {
        final Runnable volver = () -> mostrarMenu(a, host, clave, app, perfiles, iniciar, cancelar);
        new AlertDialog.Builder(a)
                .setTitle("¿Qué cuenta quitas?")
                .setItems(perfiles.toArray(new String[0]), (d, i) -> {
                    final String p = perfiles.get(i);
                    new AlertDialog.Builder(a)
                            .setMessage("¿Quitar la cuenta \"" + p + "\" de esta PC?")
                            .setPositiveButton("Quitar", (x, y) -> {
                                try {
                                    JSONObject q = pedido("quitar", app);
                                    q.put("perfil", p);
                                    enviarYSeguir(a, host, clave, q, "Quitando…",
                                            r -> mostrarMenu(a, host, clave, app, r.perfiles, iniciar, cancelar));
                                } catch (Exception e) {
                                    aviso(a, "No se pudo quitar la cuenta");
                                }
                            })
                            .setNegativeButton("No", (x, y) -> volver.run())
                            .setOnCancelListener(x -> volver.run())
                            .show();
                })
                .setNegativeButton("Atrás", (x, y) -> volver.run())
                .setOnCancelListener(x -> volver.run())
                .show();
    }

    /** Envía con un aviso de espera; si la PC responde bien sigue, si no muestra el error. */
    private static void enviarYSeguir(final Activity a, String host, String clave, JSONObject p, String texto, final AlTerminar seguir) {
        final ProgressDialog espera = ProgressDialog.show(a, null, texto, true, false);
        enviar(a, host, clave, p, r -> {
            cerrarSeguro(espera);
            if (r == null) {
                aviso(a, "No se pudo hablar con la PC. Revisa que esté encendida.");
            } else if (!r.ok) {
                aviso(a, r.error.isEmpty() ? "La PC no aceptó el pedido" : r.error);
            } else {
                seguir.listo(r);
            }
        });
    }

    // ------------------------------- red -------------------------------

    private static JSONObject pedido(String accion, String app) {
        JSONObject p = new JSONObject();
        try {
            p.put("accion", accion);
            p.put("app", app);
            p.put("ts", System.currentTimeMillis());
        } catch (Exception ignored) {}
        return p;
    }

    private static void enviar(final Activity a, final String host, final String clave, final JSONObject p, final AlTerminar fin) {
        final Handler ui = new Handler(Looper.getMainLooper());
        new Thread(() -> {
            Respuesta r = null;
            try {
                byte[] k = derivar(clave);
                String sellado = sellar(k, p.toString().getBytes(StandardCharsets.UTF_8));
                String h = host.contains(":") && !host.startsWith("[") ? "[" + host + "]" : host;
                HttpURLConnection c = (HttpURLConnection) new URL("http://" + h + ":47912/cuentas").openConnection();
                try {
                    c.setConnectTimeout(ESPERA_MS);
                    c.setReadTimeout(ESPERA_MS);
                    c.setUseCaches(false);
                    c.setDoOutput(true);
                    c.setRequestMethod("POST");
                    c.setRequestProperty("Content-Type", "text/plain");
                    try (OutputStream o = c.getOutputStream()) {
                        o.write(sellado.getBytes(StandardCharsets.US_ASCII));
                    }
                    if (c.getResponseCode() == 200) {
                        String cuerpo;
                        try (InputStream in = c.getInputStream()) {
                            cuerpo = leer(in);
                        }
                        JSONObject j = new JSONObject(new String(abrir(k, cuerpo), StandardCharsets.UTF_8));
                        r = new Respuesta();
                        r.ok = j.optBoolean("ok");
                        r.login = j.optBoolean("login");
                        r.abierto = j.optBoolean("abierto");
                        r.error = j.optString("error", "");
                        JSONArray ps = j.optJSONArray("perfiles");
                        if (ps != null) {
                            for (int i = 0; i < ps.length(); i++) {
                                r.perfiles.add(ps.getString(i));
                            }
                        }
                    } else if (c.getResponseCode() == 403) {
                        r = new Respuesta();
                        r.error = "La PC rechazó el pedido: revisa la hora del celular o vuelve a vincular la PC";
                    }
                } finally {
                    c.disconnect();
                }
            } catch (Exception e) {
                r = null; // PC sin la versión nueva o sin conexión: se sigue como antes
            }
            final Respuesta fr = r;
            ui.post(() -> {
                if (!a.isFinishing()) {
                    fin.listo(fr);
                }
            });
        }, "SelectorCuentas").start();
    }

    private static String leer(InputStream in) throws java.io.IOException {
        ByteArrayOutputStream b = new ByteArrayOutputStream();
        byte[] buf = new byte[2048];
        int n;
        while ((n = in.read(buf)) > 0) {
            b.write(buf, 0, n);
        }
        return b.toString("UTF-8");
    }

    // ----------------------------- cifrado -----------------------------

    private static byte[] derivar(String claveB64) throws Exception {
        MessageDigest h = MessageDigest.getInstance("SHA-256");
        h.update(CONTEXTO.getBytes(StandardCharsets.UTF_8));
        h.update(Base64.decode(claveB64, Base64.DEFAULT));
        return h.digest();
    }

    private static String sellar(byte[] k, byte[] datos) throws Exception {
        byte[] nonce = new byte[12];
        new SecureRandom().nextBytes(nonce);
        Cipher c = Cipher.getInstance("AES/GCM/NoPadding");
        c.init(Cipher.ENCRYPT_MODE, new SecretKeySpec(k, "AES"), new GCMParameterSpec(128, nonce));
        byte[] cifrado = c.doFinal(datos);
        byte[] todo = new byte[nonce.length + cifrado.length];
        System.arraycopy(nonce, 0, todo, 0, nonce.length);
        System.arraycopy(cifrado, 0, todo, nonce.length, cifrado.length);
        return Base64.encodeToString(todo, Base64.NO_WRAP);
    }

    private static byte[] abrir(byte[] k, String texto) throws Exception {
        byte[] todo = Base64.decode(texto.trim(), Base64.DEFAULT);
        Cipher c = Cipher.getInstance("AES/GCM/NoPadding");
        c.init(Cipher.DECRYPT_MODE, new SecretKeySpec(k, "AES"), new GCMParameterSpec(128, todo, 0, 12));
        return c.doFinal(todo, 12, todo.length - 12);
    }

    // ----------------------------- utilidades -----------------------------

    private static String claveVinculo(Context c) {
        SharedPreferences p = c.getApplicationContext().getSharedPreferences("jueganativo", Context.MODE_PRIVATE);
        return p.getString("puente_clave", null);
    }

    private static boolean esEscritorio(String nombre) {
        String n = nombre.trim().toLowerCase(Locale.ROOT);
        return n.equals("desktop") || n.equals("escritorio") || n.equals("steam big picture");
    }

    private static EditText campo(Activity a, String pista, int tipo) {
        EditText e = new EditText(a);
        e.setHint(pista);
        e.setInputType(tipo);
        e.setSingleLine(true);
        return e;
    }

    private static int dp(Activity a, float v) {
        return (int) TypedValue.applyDimension(TypedValue.COMPLEX_UNIT_DIP, v, a.getResources().getDisplayMetrics());
    }

    private static void cerrarSeguro(ProgressDialog d) {
        try {
            d.dismiss();
        } catch (Exception ignored) {}
    }

    private static void aviso(Activity a, String texto) {
        Toast.makeText(a, texto, Toast.LENGTH_LONG).show();
    }
}
