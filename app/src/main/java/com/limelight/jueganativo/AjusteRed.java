package com.limelight.jueganativo;

import android.content.Context;
import android.net.ConnectivityManager;
import android.net.Network;
import android.net.NetworkCapabilities;

import com.limelight.LimeLog;

import java.net.InetAddress;

/**
 * Calidad automática según la red: en casa usa la calidad configurada; fuera de casa
 * (Tailscale o IP pública) y con datos móviles baja el bitrate para que la imagen no se corte.
 */
public final class AjusteRed {
    public static final int MAX_REMOTO_KBPS = 15000;   // fuera de casa por Wi‑Fi
    public static final int MAX_MOVIL_KBPS = 8000;     // datos móviles

    private AjusteRed() {}

    /** true si el host está fuera de la red local (Tailscale 100.64/10 o IP pública). */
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
            return !(a.isSiteLocalAddress() || a.isLinkLocalAddress() || a.isLoopbackAddress());
        } catch (Exception e) {
            return false;
        }
    }

    public static boolean enDatosMoviles(Context ctx) {
        try {
            ConnectivityManager cm = (ConnectivityManager) ctx.getSystemService(Context.CONNECTIVITY_SERVICE);
            Network n = cm.getActiveNetwork();
            if (n == null) return false;
            NetworkCapabilities caps = cm.getNetworkCapabilities(n);
            return caps != null && caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR);
        } catch (Exception e) {
            return false;
        }
    }

    public static int elegirBitrate(Context ctx, String host, int bitrateUsuario) {
        int elegido = bitrateUsuario;
        if (enDatosMoviles(ctx)) {
            elegido = Math.min(bitrateUsuario, MAX_MOVIL_KBPS);
        } else if (esRemoto(host)) {
            elegido = Math.min(bitrateUsuario, MAX_REMOTO_KBPS);
        }
        LimeLog.info("Jueganativo: bitrate " + elegido + " kbps (usuario " + bitrateUsuario + ")");
        return elegido;
    }
}
