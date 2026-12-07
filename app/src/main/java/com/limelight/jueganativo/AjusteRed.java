package com.limelight.jueganativo;

import android.content.Context;
import android.content.SharedPreferences;
import android.net.ConnectivityManager;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.os.SystemClock;

import com.limelight.LimeLog;

import java.net.InetAddress;

/**
 * Calidad automática y adaptativa según la red.
 *
 * - En casa usa la calidad configurada; fuera de casa y con datos móviles pone un tope.
 * - Aprende: si una sesión tiene cortes repetidos, la siguiente conexión por ese tipo de red
 *   usa menos bitrate; si una sesión larga va bien, lo vuelve a subir poco a poco.
 *   (Sunshine no permite cambiar el bitrate en plena partida, así que se ajusta entre sesiones.)
 */
public final class AjusteRed {
    public static final int MAX_REMOTO_KBPS = 15000;   // fuera de casa por Wi‑Fi
    public static final int MAX_MOVIL_KBPS = 8000;     // datos móviles
    private static final int MIN_KBPS = 3000;
    private static final int MALAS_PARA_BAJAR = 3;           // avisos de red mala...
    private static final long VENTANA_MALAS_MS = 30_000;     // ...dentro de 30 s
    private static final long SESION_BUENA_MS = 5 * 60_000;  // 5 min sin cortes = subir

    private static final String PREFS = "jueganativo";

    // Estado de la sesión actual
    private static String tipoActual = "local";
    private static int bitrateActual;
    private static int bitrateUsuario;
    private static long inicioSesion;
    private static long ultimaMala;
    private static int malasSeguidas;
    private static boolean bajadoEnEstaSesion;

    private AjusteRed() {}

    /** true si el host está fuera de la red local (Tailscale 100.64/10, IP pública o el puente directo). */
    public static boolean esRemoto(String host) {
        if (host == null) return false;
        try {
            String h = host.startsWith("[") ? host.substring(1, host.indexOf(']')) : host;
            InetAddress a = InetAddress.getByName(h);
            byte[] b = a.getAddress();
            if (b.length == 4) {
                int b0 = b[0] & 0xFF, b1 = b[1] & 0xFF;
                if (b0 == 100 && b1 >= 64 && b1 <= 127) return true; // Tailscale / CGNAT
            }
            if (a.isLoopbackAddress()) return true; // puente directo de Jueganativo = fuera de casa
            return !(a.isSiteLocalAddress() || a.isLinkLocalAddress());
        } catch (Exception e) {
            return false;
        }
    }

    /**
     * Revisa todas las redes, no solo la activa: con Tailscale encendido la red activa
     * es la VPN y no dice si por debajo hay Wi‑Fi o datos móviles.
     */
    public static boolean enDatosMoviles(Context ctx) {
        try {
            ConnectivityManager cm = (ConnectivityManager) ctx.getSystemService(Context.CONNECTIVITY_SERVICE);
            boolean wifi = false, movil = false;
            for (Network n : cm.getAllNetworks()) {
                NetworkCapabilities caps = cm.getNetworkCapabilities(n);
                if (caps == null || !caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)) continue;
                if (caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) ||
                        caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET)) wifi = true;
                if (caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR)) movil = true;
            }
            return movil && !wifi;
        } catch (Exception e) {
            return false;
        }
    }

    private static SharedPreferences prefs(Context ctx) {
        return ctx.getSharedPreferences(PREFS, Context.MODE_PRIVATE);
    }

    public static int elegirBitrate(Context ctx, String host, int usuario) {
        int tope;
        if (enDatosMoviles(ctx)) {
            tipoActual = "movil";
            tope = Math.min(usuario, MAX_MOVIL_KBPS);
        } else if (esRemoto(host)) {
            tipoActual = "remoto";
            tope = Math.min(usuario, MAX_REMOTO_KBPS);
        } else {
            tipoActual = "local";
            tope = usuario;
        }
        int aprendido = prefs(ctx).getInt("bitrate_" + tipoActual, tope);
        bitrateUsuario = tope;
        bitrateActual = Math.max(MIN_KBPS, Math.min(tope, aprendido));
        inicioSesion = SystemClock.elapsedRealtime();
        malasSeguidas = 0;
        bajadoEnEstaSesion = false;
        LimeLog.info("Jueganativo: red " + tipoActual + ", bitrate " + bitrateActual + " kbps (tope " + tope + ")");
        return bitrateActual;
    }

    /**
     * Llamar cuando Moonlight avisa que la conexión es mala.
     * @return true si se decidió bajar la calidad para la próxima conexión.
     */
    public static boolean reportarMala(Context ctx) {
        long ahora = SystemClock.elapsedRealtime();
        malasSeguidas = (ahora - ultimaMala < VENTANA_MALAS_MS) ? malasSeguidas + 1 : 1;
        ultimaMala = ahora;
        if (malasSeguidas >= MALAS_PARA_BAJAR && !bajadoEnEstaSesion) {
            int nuevo = Math.max(MIN_KBPS, (int) (bitrateActual * 0.7));
            prefs(ctx).edit().putInt("bitrate_" + tipoActual, nuevo).apply();
            bajadoEnEstaSesion = true;
            LimeLog.info("Jueganativo: red inestable, próxima sesión a " + nuevo + " kbps");
            return true;
        }
        return false;
    }

    /** Llamar al terminar la sesión: si fue larga y sin cortes, sube un poco la calidad. */
    public static void finSesion(Context ctx) {
        if (inicioSesion == 0) return;
        long duracion = SystemClock.elapsedRealtime() - inicioSesion;
        boolean sinCortes = !bajadoEnEstaSesion &&
                (ultimaMala < inicioSesion || SystemClock.elapsedRealtime() - ultimaMala > SESION_BUENA_MS);
        if (duracion > SESION_BUENA_MS && sinCortes && bitrateActual < bitrateUsuario) {
            int nuevo = Math.min(bitrateUsuario, (int) (bitrateActual * 1.15));
            prefs(ctx).edit().putInt("bitrate_" + tipoActual, nuevo).apply();
            LimeLog.info("Jueganativo: sesión estable, próxima a " + nuevo + " kbps");
        }
        inicioSesion = 0;
    }
}
