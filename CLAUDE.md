# Jueganativo — guía para Claude Code

**Idioma:** el dueño del proyecto habla español (Ecuador). Responde y escribe mensajes de commit en español.

## Qué es

App para jugar juegos de PC desde el celular como si fueran nativos de Android: transmisión fluida, controles táctiles invisibles, conexión directa PC↔celular sin servidores de juego, inicio automático del juego con pantalla de carga estilo consola y perfiles de jugador.

Primer juego objetivo: **Digimon Masters Online (DMO)**.
- Launcher: `C:\MoveInteractive\LDMO\DMLauncher.exe`
- Juego: `C:\MoveInteractive\LDMO\DigimonMasters.exe`
- El ID y la contraseña se escriben en la **pantalla de inicio del juego**, no en el launcher.
- DMO no recuerda usuarios recientes.

La PC del dueño es una Dell con Intel HD 620 (solo codifica H.264 con Quick Sync) y pantalla 1366×768. El celular es Android, de 2400×1080.

## Piezas del repositorio

| Carpeta | Qué es |
|---|---|
| `app/` | Fork de **Moonlight Android** (GPLv3) renombrado a Jueganativo. El código propio está en `app/src/main/java/com/limelight/jueganativo/` y en cambios marcados con el comentario `// Jueganativo:` en `Game.java`, `PcView.java`, `NvConnection.java`, `ComputerManagerService.java`, `ShortcutTrampoline.java`. |
| `puente/` | Go. Conexión directa PC↔celular (ICE/STUN con pion + QUIC con quic-go). `tunel/` es la biblioteca, `movil/` la API para Android (gomobile), `cmd/jueganativo-pc/` el programa de Windows, `senal/` y `cmd/senal-local/` el punto de encuentro de prueba. |
| `senal-worker/` | Punto de encuentro en **Cloudflare Workers** (Durable Objects). Publicado en `wss://jueganativo-senal.jueganativo.workers.dev`. Solo intercambia credenciales y candidatos ICE; el juego nunca pasa por ahí. |
| `.github/workflows/` | `compilar-apk.yml` (APK, incluye el AAR del puente con gomobile), `puente.yml` (pruebas de extremo a extremo + `jueganativo-pc.exe`), `senal.yml` (publica el Worker con el secreto `CLOUDFLARE_API_TOKEN`). Todo se publica en la release `ultima`. |

Descargas para el usuario:
- APK: https://github.com/nandoabril9710-dev/Jueganativo-/releases/download/ultima/app-nonRoot-debug.apk
- PC: https://github.com/nandoabril9710-dev/Jueganativo-/releases/download/ultima/jueganativo-pc.exe

## Cómo funciona

### Transmisión
Sunshine (en la PC, sin modificar) + Moonlight (fork). Sunshine debe correr **como servicio o administrador**; si no, el launcher de DMO (que corre elevado) no recibe el mouse.

### Controles táctiles (`ControlesOverlay.java`)
- Mitad izquierda: joystick flotante invisible → W/A/S/D.
- Mitad derecha: arrastrar = cámara (clic derecho + movimiento relativo, recentrado automático para no trabarse en el borde). Sensibilidad Y menor que X.
- Toque = clic (35 ms de espera entre mover el cursor y hacer clic, para que DMO "vea" el cursor). Doble toque = doble clic (atacar en DMO). Mantener en la derecha = clic derecho. Pellizco = rueda. Toque con dos dedos = Tab (objetivo cercano) con vibración.
- 24 dp de borde libres para el gesto "atrás" de Android.
- Botones arriba: "Cursor" (modo mouse normal de Moonlight para menús/inventario) y "Teclado".

### Calidad (`AjusteRed.java`)
Tope de bitrate: 15 Mbps fuera de casa, 8 Mbps con datos (detecta datos aunque haya VPN). Aprende entre sesiones: si hay cortes repetidos baja 30 % la siguiente vez; si una sesión de más de 5 minutos va bien, sube 15 %. 127.0.0.1 (el puente) cuenta como remoto.

### Conexión directa (`puente/`)
- Vinculación: la PC muestra un código de 6 dígitos y el celular lo escribe (sala `vinc-<código>`). La PC entrega una sala secreta + una clave de 32 bytes.
- Cada conexión firma sus credenciales ICE con HMAC (clave de vinculación): sin la clave no se conecta. El certificado QUIC se fija por huella.
- TCP de Sunshine (47984, 47989, 48010) y el puerto de estado 47912 van por flujos QUIC. UDP (47998-48010) va en tramas propias cifradas con AES-GCM (clave derivada de TLS + clave de vinculación), sin control de congestión extra.
- En el celular, `JuegaPuente.java` mantiene el túnel abierto y Moonlight se conecta a `127.0.0.1`. En la PC, el servicio entrega el tráfico a Sunshine por la **IP de la red local**, no por 127.0.0.1.
- Registro del celular: + › "Compartir registro de conexión directa". Registro de la PC: `%LOCALAPPDATA%\Jueganativo\puente.log`.

### Programa de PC (`jueganativo-pc.exe`, Go, `-H=windowsgui`)
- Doble clic: se copia a `%LOCALAPPDATA%\Jueganativo\`, queda en `HKCU\...\Run` con `-servicio`, cierra versiones anteriores (taskkill) y muestra un menú (Sí = grabar inicio de un juego, No = vincular celular).
- `-servicio`: puente + servidor de estado en `0.0.0.0:47912` (`/estado` GET, `/fase` POST solo desde loopback).
- `-grabar`: asistente de 3 pasos: abrir launcher → clic en Iniciar (detecta la ventana del juego) → opcional: clic en la casilla del ID y en la de la contraseña **dentro del juego**. Guarda `recetas.json`, crea un ícono en el escritorio y ofrece `-configurar-sunshine` (se eleva con `runas`, edita `apps.json` de Sunshine con el comando en "detached" y `-cerrar` en el "undo", hace copia `.antes-de-jueganativo` y reinicia `SunshineService`).
- `-iniciar <nombre>` (lo ejecuta Sunshine como administrador):
  1. Si el juego ya está abierto, lo trae al frente (quick resume).
  2. Si la receta tiene login: usa la cuenta que el jugador eligió **en el celular** (`GET /eleccion`, solo loopback). Si no hay elección (ícono del escritorio o app vieja), menú de perfiles en PowerShell/WinForms en la PC. Mientras ese menú está abierto se guarda `iniciando-<nombre>.pid`, y `-cerrar` o un `-iniciar` nuevo lo cierran.
  3. Abre el launcher. No hace clic mientras haya actualización (mide los bytes escritos por los procesos de la carpeta del juego; aviso en pantalla).
  4. Hace clic en Iniciar (hasta 4 intentos) y espera la ventana del juego.
  5. Espera a que la ventana deje de cambiar de tamaño y le da 3 s más. Si hay perfil, escribe ID y contraseña con códigos de escaneo (como un teclado físico) y pulsa Enter.
  6. Sunshine pasa a prioridad alta y el juego a prioridad baja.
  7. Informa cada fase al servidor de estado.
- `-cerrar <nombre>`: WM_CLOSE al juego y al launcher; a los 12 s, taskkill.
- Perfiles en `perfiles.json`, contraseñas cifradas con **DPAPI** (usuario de Windows + entropía propia). Nunca salen de la PC.
- **Menú de cuentas en el celular** (`cuentas.go` + `SelectorCuentas.java`): al tocar un juego, la app hace `POST /cuentas` al 47912 (`listar`). Si la receta tiene login y el juego no está abierto, muestra un menú nativo (cuentas, Nuevo jugador, + Agregar cuenta, Quitar) y envía `elegir`/`agregar`; la PC guarda la elección 5 min y luego arranca la transmisión. Cuerpo y respuesta: `base64(nonce‖AES-GCM)` con clave `SHA-256("jueganativo-cuentas-v1" ‖ clave de vinculación)`, y `ts` con ±5 min. La contraseña viaja una sola vez del celular a la PC, cifrada; el celular no la guarda. Hay un vector de Java en `cuentas_test.go` para comprobar que ambos lados son compatibles.
- `prepararPC()` (en `-iniciar`): regla de Firewall para el 47912 en red privada y `qsv_preset = veryfast` en `sunshine.conf`.
- Registro del inicio: `%LOCALAPPDATA%\Jueganativo\inicio-juegos.log`.

### Pantalla de carga (`PantallaCarga.java`)
Al empezar la transmisión de una app que no es "Desktop" (después del menú de cuentas del celular), tapa la pantalla y consulta `http://<host>:47912/estado` cada 700 ms. Se oculta mientras la fase es "eligiendo" (menú de perfiles) y desaparece en "listo"/"error". Si no hay programa de PC o no hay un inicio en curso en 2,5 s, se quita.

### Menú de salida (`Game.onBackPressed`)
Pausar y salir (deja el juego abierto, quick resume) / Cerrar el juego y salir (`NvHTTP.quitApp` → Sunshine ejecuta el "undo" → `-cerrar`) / Seguir jugando.

## Cómo compilar y probar

- **Go (puente y programa de PC):** `cd puente && go test ./...`. Para Windows: `GOOS=windows go build -ldflags="-H=windowsgui" ./cmd/jueganativo-pc`. En CI la prueba también corre contra el Worker real (`JUEGANATIVO_SENAL`).
- **AAR para Android:** `gomobile bind -target=android/arm64,android/arm,android/amd64 -androidapi 21 -ldflags="-checklinkname=0" -javapkg com.jueganativo -o app/libs/puente.aar ./movil`. El `-checklinkname=0` es necesario por `wlynxg/anet` en Go ≥ 1.23.
- **APK:** `./gradlew assembleNonRootDebug`. Usa la llave fija `app/jueganativo-debug.keystore` (solo para pruebas) para que cada APK se instale encima del anterior. applicationId de prueba: `com.jueganativo.app.pruebas`.
- Cada push a `master` vuelve a compilar y publicar en la release `ultima` (unos 3 minutos).

## Problemas ya resueltos (no repetir)

- **Emparejamiento en bucle por el puente:** Sunshine 2026.914 tenía al cliente marcado como desactivado ("Client certificate identity is not enabled"). Se arregló con "Unpair All" + reinicio de Sunshine. No era el puente.
- **"No se puede instalar la app":** firma distinta entre compilaciones de CI → llave fija. Luego quedó una copia vieja oculta en el teléfono → se cambió el sufijo a `.pruebas`.
- **Toques que pedían dos clics:** faltaba la espera entre mover el cursor y hacer clic.
- **Cámara que se trababa:** el cursor llegaba al borde de la pantalla → recentrado.

## Pendientes / ideas acordadas

1. **Probar en la PC real** el asistente de 3 pasos, el menú de perfiles (PowerShell) y la escritura del ID/contraseña dentro de DMO. Nunca se ha probado en Windows: ajustar con `inicio-juegos.log`.
2. Detectar mejor la "pantalla de inicio lista" de DMO. Ahora es una heurística por tamaño de ventana estable.
3. Calidad que se ajuste en plena partida, como Parsec: requiere modificar Sunshine. Hoy se ajusta entre sesiones.
4. Reforzar el keepalive de ICE: se vio una caída a los ~2 minutos con datos móviles que se recuperó en 6 s.
5. Botón de combate inteligente (Tab + atacar; deslizar = siguiente objetivo; mantener = rueda F1–F8) y giroscopio opcional para la cámara.
6. Editor de controles y perfiles por juego para otros juegos.
7. Llave de firma real (secreto de GitHub) para publicar en Play Store; el proyecto es GPLv3, así que el código debe seguir abierto.

## Límites que el dueño ya conoce

- **No implementar macros ni bots de farmeo** para DMO (va contra las reglas del juego). Todo lo de controles debe ser una acción por toque.
- No guardar ni enviar contraseñas fuera de la PC.
