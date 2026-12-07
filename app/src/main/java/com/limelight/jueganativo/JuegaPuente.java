package com.limelight.jueganativo;

import android.content.Context;
import android.content.SharedPreferences;
import android.os.SystemClock;

import com.jueganativo.movil.Movil;
import com.limelight.LimeLog;

/**
 * Conexión directa con la PC (sin Tailscale): mantiene abierto el puente en segundo plano.
 * Moonlight se conecta a 127.0.0.1 y el puente lleva todo directo a la PC vinculada.
 */
public final class JuegaPuente {
    public static final String SENAL = "wss://jueganativo-senal.jueganativo.workers.dev";
    public static final String HOST_LOCAL = "127.0.0.1";

    private static final String PREFS = "jueganativo";
    private static final String K_SALA = "puente_sala";
    private static final String K_CLAVE = "puente_clave";

    private static Thread hilo;
    private static volatile boolean detenido;
    private static volatile String estado = "sin vincular";

    private JuegaPuente() {}

    private static SharedPreferences prefs(Context c) {
        return c.getApplicationContext().getSharedPreferences(PREFS, Context.MODE_PRIVATE);
    }

    public static boolean configurado(Context c) {
        SharedPreferences p = prefs(c);
        return p.getString(K_SALA, null) != null && p.getString(K_CLAVE, null) != null;
    }

    /** Usa el código de 6 dígitos de la PC. Bloquea: llamar fuera del hilo principal. */
    public static void vincular(Context c, String codigo) throws Exception {
        String salaClave = Movil.vincular(SENAL, codigo.trim());
        int i = salaClave.indexOf('|');
        if (i <= 0) {
            throw new IllegalStateException("respuesta de vinculación inválida");
        }
        detener();
        prefs(c).edit()
                .putString(K_SALA, salaClave.substring(0, i))
                .putString(K_CLAVE, salaClave.substring(i + 1))
                .apply();
        iniciar(c);
    }

    public static void olvidar(Context c) {
        detener();
        prefs(c).edit().remove(K_SALA).remove(K_CLAVE).apply();
        estado = "sin vincular";
    }

    /** Arranca el puente en segundo plano si hay una PC vinculada (se puede llamar muchas veces). */
    public static synchronized void iniciar(Context ctx) {
        if (!configurado(ctx) || (hilo != null && hilo.isAlive())) {
            return;
        }
        final Context app = ctx.getApplicationContext();
        detenido = false;
        hilo = new Thread(() -> {
            while (!detenido && configurado(app)) {
                if (!activo()) {
                    SharedPreferences p = prefs(app);
                    try {
                        estado = "conectando";
                        Movil.iniciar(SENAL, p.getString(K_SALA, ""), p.getString(K_CLAVE, ""), 20,
                                texto -> registrar(app, texto));
                        estado = "conectado";
                        registrar(app, "conexión directa lista");
                    } catch (Exception e) {
                        estado = "sin conexión: " + e.getMessage();
                        registrar(app, "error: " + e.getMessage());
                        dormir(5000);
                    }
                }
                dormir(2000);
            }
        }, "JuegaPuente");
        hilo.setDaemon(true);
        hilo.start();
    }

    public static synchronized void detener() {
        detenido = true;
        if (hilo != null) {
            hilo.interrupt();
            hilo = null;
        }
        try {
            Movil.detener();
        } catch (Throwable ignored) {}
    }

    public static boolean activo() {
        try {
            return Movil.activo();
        } catch (Throwable t) {
            return false;
        }
    }

    /** Espera hasta que el puente esté listo. */
    public static boolean esperarListo(long ms) {
        long fin = SystemClock.elapsedRealtime() + ms;
        while (SystemClock.elapsedRealtime() < fin) {
            if (activo()) {
                return true;
            }
            dormir(250);
        }
        return activo();
    }

    private static final java.text.SimpleDateFormat HORA =
            new java.text.SimpleDateFormat("HH:mm:ss", java.util.Locale.US);

    /** Guarda los mensajes del puente en un archivo para diagnóstico. */
    public static synchronized void registrar(Context c, String texto) {
        LimeLog.info("Puente: " + texto);
        try {
            java.io.File f = new java.io.File(c.getFilesDir(), "puente.log");
            if (f.length() > 512 * 1024) {
                //noinspection ResultOfMethodCallIgnored
                f.delete();
            }
            try (java.io.FileWriter w = new java.io.FileWriter(f, true)) {
                w.write(HORA.format(new java.util.Date()) + " " + texto + "\n");
            }
        } catch (java.io.IOException ignored) {}
    }

    public static String leerRegistro(Context c) {
        java.io.File f = new java.io.File(c.getFilesDir(), "puente.log");
        try {
            byte[] datos = java.nio.file.Files.readAllBytes(f.toPath());
            String t = new String(datos, java.nio.charset.StandardCharsets.UTF_8);
            return t.length() > 20000 ? t.substring(t.length() - 20000) : t;
        } catch (Exception e) {
            return "(sin registro todavía)";
        }
    }

    public static String estado() {
        return estado;
    }

    private static void dormir(long ms) {
        try {
            Thread.sleep(ms);
        } catch (InterruptedException ignored) {
            Thread.currentThread().interrupt();
        }
    }
}
