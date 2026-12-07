// Punto de encuentro de Jueganativo en Cloudflare Workers.
// Solo reenvía mensajes cortos entre la PC y el celular de una sala (credenciales y
// candidatos de conexión). El juego nunca pasa por aquí.
//
//   wss://<worker>/sala/<id>?rol=pc|cel

export default {
  async fetch(request, env) {
    const url = new URL(request.url);
    const m = url.pathname.match(/^\/sala\/([A-Za-z0-9_-]{6,64})$/);
    const rol = url.searchParams.get("rol");
    if (!m || (rol !== "pc" && rol !== "cel")) {
      return new Response("Jueganativo: punto de encuentro", { status: 200 });
    }
    if (request.headers.get("Upgrade") !== "websocket") {
      return new Response("Se esperaba WebSocket", { status: 426 });
    }
    const id = env.SALAS.idFromName(m[1]);
    return env.SALAS.get(id).fetch(request);
  },
};

const MAX_PENDIENTES = 64;

export class Sala {
  constructor(state) {
    this.state = state;
    this.conexiones = { pc: null, cel: null };
    this.pendientes = { pc: [], cel: [] };
  }

  async fetch(request) {
    const rol = new URL(request.url).searchParams.get("rol");
    const otro = rol === "pc" ? "cel" : "pc";
    const [cliente, servidor] = Object.values(new WebSocketPair());
    servidor.accept();

    const vieja = this.conexiones[rol];
    if (vieja) {
      try { vieja.close(1000, "reemplazada"); } catch (e) {}
    }
    this.conexiones[rol] = servidor;
    for (const msg of this.pendientes[rol]) servidor.send(msg);
    this.pendientes[rol] = [];

    servidor.addEventListener("message", (ev) => {
      if (typeof ev.data !== "string" || ev.data.length > 4096) return;
      const destino = this.conexiones[otro];
      if (destino) {
        try { destino.send(ev.data); return; } catch (e) {}
      }
      if (this.pendientes[otro].length < MAX_PENDIENTES) this.pendientes[otro].push(ev.data);
    });
    const cerrar = () => {
      if (this.conexiones[rol] === servidor) this.conexiones[rol] = null;
    };
    servidor.addEventListener("close", cerrar);
    servidor.addEventListener("error", cerrar);

    return new Response(null, { status: 101, webSocket: cliente });
  }
}
