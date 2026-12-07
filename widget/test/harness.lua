-- Test-Harness fuer widget/kumiki-deck/main.lua (wird nicht gepackt).
-- Aufruf: texlua widget/test/harness.lua   (Lua 5.3; main.lua nutzt nur 5.3/5.4-kompatible Syntax)
-- Fake-kumiki-API mit den Regeln des SDK: Canvas <= 32 Eintraege, <= 4096 Sprite-Pixel,
-- Flaeche 480x320, nur ganzzahlige Koordinaten, tone 60-4000 Hz / 20-1000 ms,
-- genau eine offene Anfrage (request ODER local_get), local_get-Mindestabstand 5 s.
-- main.lua laeuft in einer Sandbox mit NUR den im SDK genannten String-/Table-Funktionen (keine math).
local here = (arg and arg[0] or "harness.lua"):match("^(.*)/[^/]*$") or "."
local MAIN = os.getenv("KD_MAIN") or (here .. "/../kumiki-deck/main.lua")
local OUT = here .. "/../preview/scenes.json"

---------------------------------------------------------------- JSON
local function jdecode(s)
  local i = 1
  local function ws() while true do local c = s:sub(i, i); if c == " " or c == "\n" or c == "\t" or c == "\r" then i = i + 1 else return end end end
  local val
  local function str()
    i = i + 1
    local out = {}
    while true do
      local c = s:sub(i, i)
      if c == "" then error("eof") end
      if c == '"' then i = i + 1; return table.concat(out) end
      if c == "\\" then
        local n = s:sub(i + 1, i + 1)
        local map = { n = "\n", t = "\t", r = "\r", b = "\b", f = "\f", ["/"] = "/", ["\\"] = "\\", ['"'] = '"' }
        if n == "u" then out[#out + 1] = utf8.char(tonumber(s:sub(i + 2, i + 5), 16)); i = i + 6
        else out[#out + 1] = map[n] or error("esc"); i = i + 2 end
      else out[#out + 1] = c; i = i + 1 end
    end
  end
  function val()
    ws()
    local c = s:sub(i, i)
    if c == "{" then
      i = i + 1; local t = {}; ws()
      if s:sub(i, i) == "}" then i = i + 1; return t end
      while true do
        ws(); local k = str(); ws()
        if s:sub(i, i) ~= ":" then error("colon") end
        i = i + 1; t[k] = val(); ws()
        local d = s:sub(i, i); i = i + 1
        if d == "}" then return t elseif d ~= "," then error("obj") end
      end
    elseif c == "[" then
      i = i + 1; local t = {}; ws()
      if s:sub(i, i) == "]" then i = i + 1; return t end
      while true do
        t[#t + 1] = val(); ws()
        local d = s:sub(i, i); i = i + 1
        if d == "]" then return t elseif d ~= "," then error("arr") end
      end
    elseif c == '"' then return str()
    elseif s:sub(i, i + 3) == "true" then i = i + 4; return true
    elseif s:sub(i, i + 4) == "false" then i = i + 5; return false
    elseif s:sub(i, i + 3) == "null" then i = i + 4; return nil
    else
      local num = s:match("^-?%d+%.?%d*[eE]?[+-]?%d*", i)
      if not num or num == "" then error("json at " .. i) end
      i = i + #num
      return math.tointeger(tonumber(num)) or tonumber(num)
    end
  end
  local v = val(); ws()
  if i <= #s then error("trailing") end
  return v
end
local function jencode(v)
  local t = type(v)
  if t == "table" then
    if #v > 0 or next(v) == nil then
      local o = {}; for _, x in ipairs(v) do o[#o + 1] = jencode(x) end
      return "[" .. table.concat(o, ",") .. "]"
    end
    local keys = {}; for k in pairs(v) do keys[#keys + 1] = tostring(k) end
    table.sort(keys)
    local o = {}
    for _, k in ipairs(keys) do o[#o + 1] = jencode(k) .. ":" .. jencode(v[k] ~= nil and v[k] or v[tonumber(k)]) end
    return "{" .. table.concat(o, ",") .. "}"
  elseif t == "string" then
    return '"' .. v:gsub('[%c"\\]', function(c) return string.format("\\u%04x", c:byte()) end) .. '"'
  elseif t == "number" then
    if math.type(v) == "integer" then return tostring(v) end
    return string.format("%.17g", v)
  end
  return tostring(v)
end

---------------------------------------------------------------- Fake-Geraet
local T = 0                       -- millis
local settings = { sound = true }
local pend = nil                  -- offene Anfrage
local later = {}                  -- weitere eingereihte local_post-Auftraege (Firmware-Warteschlange)
local inTap = false
local postTimes = {}
local calls = { requests = {}, locals = {}, tones = {}, violations = {}, rejected = 0 }
local lastLG = -1e9
local scenes, lastScene = {}, nil
local fails, passes = 0, 0
local W, H = 480, 320

local function ck(cond, msg)
  if cond then passes = passes + 1 else fails = fails + 1; io.write("  FAIL: ", msg, "\n") end
end
local function viol(msg) calls.violations[#calls.violations + 1] = msg; ck(false, "Verstoss: " .. msg) end

local roles = { accent = 1, background = 1, text = 1, muted = 1 }
local function colorok(c) return type(c) == "string" and (roles[c] or c:match("^#%x%x%x%x%x%x$")) and true or false end
local function isint(n) return math.type(n) == "integer" end
local function ulen(s) local k = 0; for i = 1, #s do local b = s:byte(i); if b < 128 or b >= 192 then k = k + 1 end end; return k end

local function check_scene(sc)
  ck(sc.rotation == 90 or sc.rotation == 0, "rotation 90 (quer) oder 0 (hochkant)")
  if sc.rotation == 0 then W, H = 320, 480 else W, H = 480, 320 end
  local items = sc.items
  ck(type(items) == "table" and #items >= 1 and #items <= 32, "Eintraege <= 32 (" .. tostring(items and #items) .. ")")
  local px, rects, boxes = 0, {}, {}
  for n, it in ipairs(items) do
    local ty = it.type
    ck(isint(it.x) and isint(it.y), "ganzzahlige x/y in Eintrag " .. n .. " " .. tostring(ty) .. " " .. tostring(it.x) .. "," .. tostring(it.y))
    if ty == "rect" then
      ck(isint(it.w) and isint(it.h) and it.w > 0 and it.h > 0, "rect w/h")
      ck(it.x >= 0 and it.y >= 0 and it.x + it.w <= W and it.y + it.h <= H, "rect innerhalb 480x320")
      ck(colorok(it.color), "rect Farbe " .. tostring(it.color))
      if it.y >= 30 then rects[#rects + 1] = it end
    elseif ty == "text" then
      ck(type(it.text) == "string" and it.text ~= "", "Text vorhanden")
      ck(it.size == 1 or it.size == 2 or it.size == 3, "Textgroesse 1..3")
      ck(it.color == nil or colorok(it.color), "Text Farbe " .. tostring(it.color))
      local w, h = ulen(it.text) * 6 * it.size, 8 * it.size
      ck(it.x >= 0 and it.y >= 0 and it.x + w <= W and it.y + h <= H, "Text innerhalb 480x320: '" .. it.text .. "' x=" .. it.x .. " w=" .. w)
      if it.y >= 30 then boxes[#boxes + 1] = { x = it.x, y = it.y, w = ulen(it.text) * 13 * it.size // 2, h = h, what = "Text " .. it.text } end
    elseif ty == "ticker" then
      ck(type(it.text) == "string" and it.text ~= "" and it.size == 2, "Ticker Text/Groesse")
      ck(isint(it.w) and it.w > 0 and it.x + it.w <= W and isint(it.speed) and it.speed > 0, "Ticker Breite/Tempo")
      if it.y >= 30 then boxes[#boxes + 1] = { x = it.x, y = it.y, w = it.w, h = 16, what = "Ticker " .. it.text } end
    elseif ty == "sprite" then
      ck(isint(it.scale) and it.scale >= 1, "sprite scale ganzzahlig")
      local pal = it.palette
      ck(type(pal) == "table" and #pal >= 1 and #pal <= 15, "Palette 1..15")
      for _, c in ipairs(pal or {}) do ck(colorok(c), "Palettenfarbe " .. tostring(c)) end
      local fr = it.frames
      ck(type(fr) == "table" and #fr >= 1 and #fr <= 8, "Frames 1..8")
      local rows = fr[1]
      local w = #rows[1]
      ck(#rows >= 1 and #rows <= 32 and w >= 1 and w <= 32, "Sprite <= 32x32")
      for _, r in ipairs(rows) do
        ck(type(r) == "string" and #r == w, "Zeilenbreite gleich")
        for ch in r:gmatch(".") do
          ck(ch:match("^[0-9A-F]$") ~= nil and tonumber(ch, 16) <= #pal, "Pixelindex " .. ch .. " <= Palette " .. #pal)
        end
      end
      px = px + #rows * w * #fr
      ck(it.x >= 0 and it.y >= 0 and it.x + w * it.scale <= W and it.y + #rows * it.scale <= H, "Sprite innerhalb 480x320")
      boxes[#boxes + 1] = { x = it.x, y = it.y, w = w * it.scale, h = #rows * it.scale, what = "Sprite" }
    else
      ck(false, "unerwarteter Typ " .. tostring(ty))
    end
  end
  ck(px <= 4096, "Sprite-Pixel <= 4096 (" .. px .. ")")
  -- Inhalte muessen vollstaendig in einer Tastenflaeche liegen
  for _, b in ipairs(#rects > 0 and boxes or {}) do
    local inside = false
    for _, r in ipairs(rects) do
      if b.x >= r.x and b.y >= r.y and b.x + b.w <= r.x + r.w and b.y + b.h <= r.y + r.h then inside = true end
    end
    ck(inside, b.what .. " liegt in einer Taste (" .. b.x .. "," .. b.y .. "," .. b.w .. "x" .. b.h .. ")")
  end
  -- Tasten ueberlappen nicht
  for a = 1, #rects do for b = a + 1, #rects do
    local p, q = rects[a], rects[b]
    ck(p.x + p.w <= q.x or q.x + q.w <= p.x or p.y + p.h <= q.y or q.y + q.h <= p.y, "Tasten ueberlappen nicht")
  end end
  return px, #items
end

local kumiki = {}
function kumiki.millis() return T end
function kumiki.datetime()
  local mins = 12 * 60 + 34 + T // 60000
  return { year = 2026, month = 12, day = 3, hour = (mins // 60) % 24, min = mins % 60, sec = 0, wday = 4 }
end
function kumiki.get(k)
  if k == "token" then return settings.token and "{{secret.token}}" or nil end
  return settings[k]
end
function kumiki.json(s)
  if type(s) ~= "string" then return nil end
  local ok, v = pcall(jdecode, s)
  if ok then return v end
  return nil
end
function kumiki.tone(hz, ms)
  ck(isint(hz) and hz >= 60 and hz <= 4000 and isint(ms) and ms >= 20 and ms <= 1000, "tone-Grenzen " .. tostring(hz) .. "/" .. tostring(ms))
  calls.tones[#calls.tones + 1] = { hz, ms }
  return true
end
function kumiki.canvas(sc)
  local px, n = check_scene(sc)
  lastScene = sc
  calls.canvas = (calls.canvas or 0) + 1
  calls.maxItems = math.max(calls.maxItems or 0, n)
  calls.maxPx = math.max(calls.maxPx or 0, px)
  return true
end
function kumiki.request() viol("kumiki.request: das Deck braucht kein Internet mehr"); return nil, "nein" end
-- kumiki.local_post (Firmware 0.24): nur in on_tap/on_button, <= 256 Bytes, <= 5/s, Warteschlange 4
function kumiki.local_post(key, body)
  ck(inTap, "local_post nur in on_tap/on_button")
  ck(key == "press", "local_post-Schluessel press")
  ck(type(body) == "string" and #body <= 256, "Body <= 256 Bytes")
  local n = 0
  for _, t in ipairs(postTimes) do if T - t < 1000 then n = n + 1 end end
  if n >= 5 then return nil, "Zu viele Tastendruecke" end
  if #later >= 4 then return nil, "Warteschlange voll" end
  postTimes[#postTimes + 1] = T
  local r = { kind = "press", key = key, body = body }
  calls.requests[#calls.requests + 1] = r
  if pend then later[#later + 1] = r else pend = r end
  return true
end
function kumiki.local_get(key)
  if pend then viol("local_get bei offener Anfrage"); return nil, "busy" end
  ck(key == "model", "local_get-Schluessel model")
  if T - lastLG < 5000 then calls.rejected = calls.rejected + 1; ck(false, "local_get unter 5 s Abstand"); return nil, "zu frueh" end
  lastLG = T
  pend = { kind = "model" }
  calls.locals[#calls.locals + 1] = T
  return true
end

---------------------------------------------------------------- Sandbox
local env = {
  kumiki = kumiki, type = type, tostring = tostring, tonumber = tonumber, pairs = pairs, ipairs = ipairs,
  string = {}, table = { insert = table.insert, remove = table.remove, concat = table.concat },
}
for _, k in ipairs({ "byte", "char", "format", "len", "lower", "reverse", "sub", "upper" }) do env.string[k] = string[k] end
local fh = assert(io.open(MAIN, "rb")); local src = fh:read("a"); fh:close()
ck(#src <= 12288, "main.lua <= 12 KiB (" .. #src .. ")")
local chunk = assert(load(src, "main.lua", "t", env))
chunk()
local W_ = env  -- die Widget-Handler stehen jetzt in env

local function guard(name, ...)
  inTap = name == "on_tap" or name == "on_button"
  local f = env[name]
  if not f then return end
  local cnt = 0
  debug.sethook(function(ev,l) local i=debug.getinfo(2,"S") if i.source=="main.lua" then cnt=cnt+1 if os.getenv("KD_PROF") then LINES=LINES or {} local ll=debug.getinfo(2,"l").currentline LINES[ll]=(LINES[ll] or 0)+1 end end end, os.getenv("KD_VM") and "" or "l", os.getenv("KD_VM") and 1 or nil)
  local ok, err = xpcall(f, debug.traceback, ...)
  debug.sethook()
  OPS = OPS or {}
  if cnt > (OPS[name] or 0) then OPS[name] = cnt end
  if os.getenv("KD_SEQ") and REAL then io.write(name, "=", cnt, " ") end
  if not ok then ck(false, name .. " wirft Fehler: " .. tostring(err)) end
end
-- Das Widget baut Seiten stueckweise (Ausfuehrungslimit): nach jedem Ereignis
-- ein paar Ticks ohne Zeitfortschritt laufen lassen, bis nichts mehr aussteht.
local raw_guard = guard
guard = function(name, ...)
  raw_guard(name, ...)
  if name ~= "on_tick" and name ~= "on_tap" then for _ = 1, 24 do raw_guard("on_tick") end end
end
local function status_text()
  local t = {}
  for _, it in ipairs(lastScene and lastScene.items or {}) do if it.type == "text" and it.y < 30 then t[#t + 1] = it.text end end
  return table.concat(t, " | ")
end
local function snap(name) scenes[#scenes + 1] = { name = name, rot = lastScene and lastScene.rotation or 90, items = lastScene and lastScene.items or {} } end
local autoModel = nil
local function answer(status, body, err)
  assert(pend, "keine offene Anfrage")
  local p = pend; pend = table.remove(later, 1)
  guard("on_http", status, body, err)
  return p
end
local function tick()
  T = T + 1000; guard("on_tick")
  if autoModel and pend and pend.kind == "model" then answer(200, autoModel) end
end
local function advance(ms) local e = T + ms; while T < e do tick() end end
local function wait_model(maxs) for _ = 1, maxs do if pend and pend.kind == "model" then return true end; tick() end; return pend ~= nil and pend.kind == "model" end
local function event(tbl) guard("on_event", "external.message", { id = "e" .. T, topic = "deck", value = jencode(tbl) }) end

---------------------------------------------------------------- Modelle
local function icon(pal, f)
  local rows = {}
  for y = 0, 15 do
    local r = {}
    for x = 0, 15 do r[#r + 1] = string.format("%X", f(x, y) or 0) end
    rows[#rows + 1] = table.concat(r)
  end
  return { p = pal, d = rows }
end
local function circ(x, y, r) return (x - 7.5) ^ 2 + (y - 7.5) ^ 2 <= r * r end
local icons = {
  mic = icon({ "FFFFFF" }, function(x, y)
    if x >= 6 and x <= 9 and y >= 1 and y <= 9 then return 1 end
    if y >= 7 and y <= 11 and (x == 4 or x == 11) then return 1 end
    if y == 11 and x >= 4 and x <= 11 then return 1 end
    if (x == 7 or x == 8) and y >= 12 and y <= 14 then return 1 end
    if y == 15 and x >= 5 and x <= 10 then return 1 end
  end),
  ["mic-off"] = icon({ "FFFFFF", "FFD0D0" }, function(x, y)
    if x >= 6 and x <= 9 and y >= 1 and y <= 9 then return 2 end
    if x == y then return 1 end
    if x == y + 1 then return 1 end
    if (x == 7 or x == 8) and y >= 12 and y <= 14 then return 2 end
  end),
  live = icon({ "FFFFFF", "FF4D4D" }, function(x, y) if circ(x, y, 3.5) then return 2 end; if circ(x, y, 7) and not circ(x, y, 5.5) then return 1 end end),
  rec = icon({ "FF5C5C" }, function(x, y) if circ(x, y, 6) then return 1 end end),
  play = icon({ "FFFFFF" }, function(x, y) if x >= 4 and x <= 12 and math.abs(y - 7.5) < (12.5 - x) * 0.9 then return 1 end end),
  ["vol-up"] = icon({ "FFFFFF" }, function(x, y) if x % 3 ~= 2 and y >= 15 - (x // 3 + 1) * 3 and x <= 13 then return 1 end end),
  ["vol-down"] = icon({ "FFFFFF" }, function(x, y) if x % 3 ~= 2 and y >= 15 - (x // 3 + 1) * 2 and x <= 8 then return 1 end end),
  light = icon({ "FFE066", "FFFFFF" }, function(x, y) if circ(x, y, 5) and y < 10 then return 1 end; if x >= 6 and x <= 9 and y >= 11 and y <= 14 then return 2 end end),
  ["a:42"] = icon({ "FF8844", "44AAFF", "FFFFFF" }, function(x, y) if (x + y) % 2 == 0 then return 1 + (x // 6) end end),
}
local function full(x, y) return 1 end
for _, k in ipairs({ "cam", "scene", "app", "home", "chat", "link", "timer", "star", "power", "lock", "folder", "text" }) do
  icons[k] = icon({ "FFFFFF", "C0C0C0" }, function(x, y) if (x == 0 or y == 0 or x == 15 or y == 15) then return 1 end; if (x * 3 + y * 5 + #k) % 7 == 0 then return 2 end end)
end

local function btn(n, x, y, w, h, l, i, bg, extra)
  local b = { n = n, x = x, y = y, w = w, h = h, l = l, i = i, bg = bg, fg = "FFFFFF", on = 0 }
  for k, v in pairs(extra or {}) do b[k] = v end
  return b
end
local function modelA(seq)
  local p0 = { n = "Streaming", r = 2, c = 4, b = {
    btn(1, 0, 0, 1, 1, "Mikro", "mic", "30A46C", { ol = "Stumm", oi = "mic-off", obg = "E5484D", ofg = "FFFFFF" }),
    btn(2, 1, 0, 2, 1, "Szene Gaming", "a:42", "6E56CF"),
    btn(5, 0, 1, 1, 1, "Aufnahme", "rec", "3A3A44"),
    btn(6, 1, 1, 1, 1, "Musik", "play", "0091FF"),
    btn(7, 2, 1, 1, 1, "Leiser", "vol-down", "3A3A44"),
    btn(8, 3, 1, 1, 1, "Lauter", "vol-up", "3A3A44"),
  } }
  local names = { "Cam", "Szene", "Apps", "Home", "Chat", "Link", "Timer", "Stern", "Power", "Sperre", "Ordner", "Text", "Mikro", "Live", "Rec" }
  local keys = { "cam", "scene", "app", "home", "chat", "link", "timer", "star", "power", "lock", "folder", "text", "mic", "live", "rec" }
  local p1 = { n = "Programme", r = 3, c = 5, b = {} }
  for k = 1, 15 do
    local x, y = (k - 1) % 5, (k - 1) // 5
    p1.b[k] = btn(y * 5 + x + 1, x, y, 1, 1, names[k], keys[k], ({ "3A3A44", "30A46C", "0091FF", "E5484D", "6E56CF" })[(k % 5) + 1])
  end
  local p2 = { n = "Büro-Licht", r = 1, c = 3, b = {
    btn(1, 0, 0, 2, 1, "Licht Büro", "light", "B58900", { fg = "000000" }),
    btn(3, 2, 0, 1, 1, "Aus", "power", "3A3A44"),
  } }
  return { v = 2, pn = "Standard", seq = seq or 1796293222583, ac = "F57A1F", snd = 1, pg = 0, st = { m = 0, l = 0, r = 0 },
    pages = { p0, p1, p2 }, icons = icons }
end

local function reset_calls()
  calls.requests = {}; calls.locals = {}; calls.tones = {}; calls.violations = {}; calls.rejected = 0
end
local function boot(model, label)
  -- Frischer Start des Widgets: neuen Chunk in neuer Umgebung laden
  T = T + 100000; pend = nil; later = {}; postTimes = {}; lastLG = -1e9; reset_calls()
  local e = { kumiki = kumiki, type = type, tostring = tostring, tonumber = tonumber, pairs = pairs, ipairs = ipairs,
    string = env.string, table = env.table }
  for k in pairs(env) do env[k] = nil end
  for k, v in pairs(e) do env[k] = v end
  assert(load(src, "main.lua", "t", env))()
  guard("on_start")
  if model then
    ck(pend and pend.kind == "model", label .. ": Start fordert Modell an")
    answer(200, jencode(model))
  end
end

local function rect_centers() -- Mitten der Tasten aus dem letzten Canvas
  local out = {}
  for _, it in ipairs(lastScene.items) do
    if it.type == "rect" and it.y >= 30 then out[#out + 1] = { x = it.x + it.w // 2, y = it.y + it.h // 2, r = it } end
  end
  return out
end
local function relay_done(status) if pend then return answer(status or 200, "{}") end end

---------------------------------------------------------------- Szenarien
local function section(name) io.write("== ", name, "\n") end

section("1 Start ohne Modell")
boot(nil)
ck(pend and pend.kind == "model", "Start: local_get(model)")
ck(status_text():find("Modell fehlt", 1, true) ~= nil, "Statuszeile 'Modell fehlt': " .. status_text())
snap("1-modell-fehlt")
answer(nil, nil, "connect failed")
ck(status_text():find("Modell fehlt", 1, true) ~= nil, "weiter 'Modell fehlt' nach Fehler")
ck(#calls.locals == 1, "kein sofortiger zweiter Abruf")
advance(9000)
ck(#calls.locals == 1, "Nachplanen erst nach 10 s")
advance(3000)
ck(#calls.locals == 2 and pend and pend.kind == "model", "Wiederholung nach Fehler")
answer(200, "kein json")
ck(status_text():find("Modell fehlt", 1, true) ~= nil, "ungueltiges Modell -> 'Modell fehlt'")
ck(not calls.violations[1], "keine Verstoesse")

section("2 Modell mit 3 Seiten, Zeichnen")
local A = modelA()
boot(A, "A")
autoModel = jencode(A)
ck(not pend, "nach Modell keine offene Anfrage")
local st = status_text()
ck(st:find("Streaming", 1, true) and st:find("Standard", 1, true) and st:find("12:%d%d"), "Statuszeile Name/Seite/Uhrzeit: " .. st)
ck(#rect_centers() == 6, "6 Tasten gezeichnet")
snap("2-streaming-2x4")

section("3 Tipp auf jede Zelle (Body, Header, Zellnummer)")
local nid_expect = 0
local function tap_all(pageidx, mdl)
  local pg = mdl.pages[pageidx + 1]
  local cs = rect_centers()
  ck(#cs == #pg.b, "Seite " .. pageidx .. ": " .. #pg.b .. " Rechtecke (" .. #cs .. ")")
  for k, b in ipairs(pg.b) do
    local before = #calls.requests
    T = T + 250
    guard("on_tap", cs[k].x, cs[k].y, nil)
    nid_expect = nid_expect + 1
    local want = string.format("kd2|%d|%d|%d|%d", mdl.seq, pageidx, b.y * pg.c + b.x + 1, nid_expect)
    ck(#calls.requests == before + 1, "Tipp sendet genau eine Anfrage (Seite " .. pageidx .. ", Taste " .. k .. ")")
    local rq = calls.requests[#calls.requests]
    ck(rq and rq.body == want, "Body " .. tostring(rq and rq.body) .. " == " .. want)
    ck(rq and rq.kind == "press", "lokal an den PC (local_post)")
    ck(b.n == b.y * pg.c + b.x + 1, "Testmodell konsistent")
    relay_done(200)
  end
end
tap_all(0, A)
snap("3-nach-tipp")
-- Spanne: rechte Haelfte der Spannweite ergibt ebenfalls Ankerzelle 2
do
  local cs = rect_centers()
  local r = cs[2].r
  T = T + 1000
  guard("on_tap", r.x + r.w - 10, r.y + 10, nil)
  nid_expect = nid_expect + 1
  ck(calls.requests[#calls.requests].body:find("|0|2|" .. nid_expect, 1, true) ~= nil, "Spannweite rechte Haelfte -> Zelle 2")
  relay_done()
  -- leere Zelle 4 (x=3,y=0) und Statuszeile: kein Versand
  local n = #calls.requests
  guard("on_tap", cs[6].x, cs[2].y, nil)
  guard("on_tap", 100, 10, nil)
  ck(#calls.requests == n and not pend, "leere Zelle / Statuszeile senden nichts")
end
guard("on_swipe", "left")
snap("3-programme-3x5")
ck(status_text():find("Programme", 1, true) and true, "Wischen links -> Seite 2: " .. status_text())
tap_all(1, A)
guard("on_swipe", "left")
ck(status_text():find("Büro", 1, true), "Seite 3")
snap("3-buero-1x3")
tap_all(2, A)
guard("on_swipe", "left")
ck(status_text():find("Streaming", 1, true), "Wischen umlaufend")
guard("on_swipe", "right")
ck(status_text():find("Büro", 1, true), "Wischen rechts rueckwaerts")
guard("on_swipe", "right"); guard("on_swipe", "right")
ck(status_text():find("Streaming", 1, true), "zurueck auf Seite 1")

section("4 Klickton")
reset_calls()
do
  local cs = rect_centers()
  guard("on_tap", cs[1].x, cs[1].y, nil); relay_done()
  ck(#calls.tones == 1 and calls.tones[1][1] == 1800 and calls.tones[1][2] == 20, "tone(1800,20) bei snd=1 und sound=true")
  settings.sound = false
  guard("on_tap", cs[1].x, cs[1].y, nil); relay_done()
  ck(#calls.tones == 1, "kein Ton bei sound=false")
  settings.sound = true
end

section("5 st-Ereignis: on-Bits, fx, Live, Meldung")
do
  while pend do answer(200, jencode(A)) end
  advance(2000)
  local before = rect_centers()[1].r.color
  event({ k = "st", q = A.seq, m = 1, l = 1, r = 0, o = { ["0"] = "10000000", ["1"] = "000000000000000", ["2"] = "000" }, f = { 0, 1, 1 }, x = "OBS: Szene gewechselt" })
  local cs = rect_centers()
  snap("5-st-mikro-stumm-live")
  ck(cs[1].r.color ~= before, "Taste 1 'an': Farbe geaendert (" .. before .. " -> " .. cs[1].r.color .. ")")
  local hasStumm = false
  for _, it in ipairs(lastScene.items) do if it.text == "Stumm" then hasStumm = true end end
  ck(hasStumm, "Label im an-Zustand 'Stumm'")
  ck(status_text():find("LIVE", 1, true) and not status_text():find("STUMM", 1, true), "Statuszeile LIVE (ohne Mikro): " .. status_text())
  ck(status_text():find("OBS: Szene gewechselt", 1, true), "Meldung x sichtbar: " .. status_text())
  advance(2000)
  ck(cs[1].r.color ~= nil, "weiter lebendig")
  advance(5000)
  ck(not status_text():find("OBS:", 1, true), "Meldung verschwindet")
  event({ k = "st", q = A.seq, m = 0, l = 0, r = 1, o = { ["0"] = "00000000" }, f = { 0, 5, 0 } })
  ck(status_text():find("REC", 1, true) and not status_text():find("LIVE", 1, true), "REC an, LIVE aus: " .. status_text())
  snap("5-st-rec-fehler")
  local c2 = rect_centers()
  ck(c2[1].r.color == before, "Taste 1 wieder 'aus' (" .. tostring(before) .. " vs " .. tostring(c2[1].r.color) .. ")")
  ck(c2[3].r.color ~= "#3A3A44", "fx-Fehlerfarbe auf Zelle 5 (" .. c2[3].r.color .. ")")
  advance(3000)
  ck(rect_centers()[3].r.color == "#3A3A44", "fx klingt ab")
  -- veralteter Ereignis (q kleiner) wird ignoriert, neuere q loest Nachladen aus
  event({ k = "st", q = A.seq - 5, l = 1 })
  ck(not status_text():find("LIVE", 1, true), "veraltetes st ignoriert")
  event({ k = "st", q = A.seq, m = 0, l = 0, r = 0, o = {} })
end

section("6 rl-Ereignis innerhalb 5 s")
do
  autoModel = nil
  local B = modelA(A.seq + 1); B.pages[1].b[1].l = "Neu"
  local B2 = modelA(A.seq + 2); B2.pages[1].b[1].l = "Neu2"
  event({ k = "rl", q = B.seq })
  ck(wait_model(10), "rl loest Abruf aus")
  answer(200, jencode(B))
  reset_calls()
  local tprev = lastLG
  event({ k = "rl", q = B2.seq })
  ck(pend == nil and #calls.locals == 0, "rl <5 s nach letztem Abruf: noch kein Abruf (Firmware-Abstand)")
  ck(wait_model(10), "Abruf nachgeplant")
  ck(lastLG - tprev >= 5000, "Abstand zum letzten Abruf " .. (lastLG - tprev) .. " ms")
  answer(200, jencode(B2))
  local has = false
  for _, it in ipairs(lastScene.items) do if it.text == "Neu2" then has = true end end
  ck(has, "neues Modell gezeichnet")
  guard("on_tap", rect_centers()[1].x, rect_centers()[1].y, nil)
  ck(calls.requests[#calls.requests].body:find("kd2|" .. B2.seq .. "|0|1|", 1, true) == 1, "Tipp nutzt neue seq: " .. calls.requests[#calls.requests].body)
  relay_done()
  ck(calls.rejected == 0, "kein Abruf unter 5 s Abstand")
  A = B2
  autoModel = jencode(A)
end

section("7 Fehler beim Senden an den PC")
do
  local cs = rect_centers()
  guard("on_tap", cs[1].x, cs[1].y, nil); relay_done(500)
  ck(status_text():find("PC antwortet nicht", 1, true), "HTTP 500: " .. status_text())
  snap("7-pc-fehler")
  advance(5000)
  guard("on_tap", cs[1].x, cs[1].y, nil); answer(nil, nil, "timeout")
  ck(status_text():find("PC antwortet nicht", 1, true), "Netzfehler: " .. status_text())
  advance(5000)
  guard("on_tap", cs[1].x, cs[1].y, nil); relay_done(401)
  ck(status_text():find("PC-Token falsch", 1, true), "HTTP 401: " .. status_text())
  advance(8000)
end

section("8 Viele schnelle Tipps (Firmware-Grenze 5/s)")
do
  advance(10000)
  autoModel = nil
  if pend then answer(200, jencode(A)) end
  reset_calls()
  local cs = rect_centers()
  for k = 1, 9 do guard("on_tap", cs[(k - 1) % #cs + 1].x, cs[(k - 1) % #cs + 1].y, nil) end
  ck(#calls.requests == 5, "Firmware nimmt 5 an (" .. #calls.requests .. ")")
  ck(status_text():find("Zu viele", 1, true) or status_text():find("Warteschlange", 1, true), "Ablehnung wird angezeigt: " .. status_text())
  snap("8-zu-schnell")
  local sent = 0
  while pend do answer(200, "{}"); sent = sent + 1; if sent > 20 then break end end
  ck(sent == 5, "5 Antworten (" .. sent .. ")")
  local last = 0
  for _, r in ipairs(calls.requests) do
    local id = tonumber(r.body:match("|(%d+)$"))
    ck(id > last, "IDs aufsteigend"); last = id
  end
  ck(#calls.violations == 0, "keine Verstoesse")
end

section("9 Tipp waehrend Modellabruf, Status in der Antwort")
do
  ck(wait_model(400), "Periodenabruf offen")
  reset_calls()
  local cs = rect_centers()
  guard("on_tap", cs[2].x, cs[2].y, nil)
  ck(#calls.requests == 1 and later[1] and later[1].kind == "press", "Tipp wird sofort eingereiht")
  answer(200, jencode(A))
  ck(pend and pend.kind == "press", "danach Tastendruck")
  -- Antwort mit neuem an/aus-Zustand: Taste 1 (Zelle 1) sofort umgeschaltet
  local bits = string.rep("0", 16):gsub("^0", "1")
  answer(200, jencode({ k = "st", q = A.seq, m = 1, l = 0, r = 1, o = { ["0"] = bits } }))
  ck(status_text():find("REC", 1, true), "Status aus der Antwort sofort sichtbar: " .. status_text())
  -- Seitenwechsel per Taste: Antwort mit Zielseite j und Zaehler jn
  T = T + 1000
  guard("on_tap", cs[2].x, cs[2].y, nil)
  answer(200, jencode({ k = "st", q = A.seq, m = 0, l = 0, r = 0, j = 1, jn = 7 }))
  ck(status_text():find("Programme", 1, true), "Seitensprung aus der Antwort: " .. status_text())
  event({ k = "st", q = A.seq, m = 0, j = 0, jn = 7 })
  ck(status_text():find("Programme", 1, true), "gleicher Zaehler springt nicht erneut: " .. status_text())
  guard("on_swipe", "right")
  ck(status_text():find("Streaming", 1, true), "Wischen zurueck: " .. status_text())
  ck(#calls.violations == 0, "keine Verstoesse")
end

section("10 PC offline / Wiederkehr")
do
  ck(wait_model(400), "Abruf")
  answer(nil, nil, "timeout")
  ck(status_text():find("PC offline", 1, true), "PC offline: " .. status_text())
  ck(#rect_centers() == 6, "Modell bleibt sichtbar")
  snap("10-pc-offline")
  ck(wait_model(15), "Wiederholung")
  answer(200, jencode(A))
  ck(not status_text():find("PC offline", 1, true), "wieder online")
  ck(wait_model(400), "naechster Abruf")
  answer(401, "no")
  ck(status_text():find("PC-Token falsch", 1, true), "401: " .. status_text())
  ck(wait_model(15), "Wiederholung nach 401")
  answer(200, jencode(A))
end

section("11 Periodisches Laden ohne/mit Sender")
do
  boot(modelA(), "P")
  reset_calls()
  local t0 = T
  for _ = 1, 200 do tick(); if pend then answer(200, jencode(modelA())) end end
  ck(#calls.locals >= 2 and #calls.locals <= 4, "ohne Sender ca. alle 60 s (" .. #calls.locals .. " in 200 s)")
  for i = 2, #calls.locals do ck(calls.locals[i] - calls.locals[i - 1] >= 5000, "Abstand >= 5 s") end
  reset_calls()
  event({ k = "st", q = modelA().seq, l = 0 })
  for _ = 1, 200 do tick(); if pend then answer(200, jencode(modelA())) end end
  ck(#calls.locals <= 1, "mit Sender selten (" .. #calls.locals .. ")")
  ck(calls.rejected == 0, "kein zu frueher Abruf")
end

section("12 Budget: viele Tasten, grosse Icons, defensive Modelle")
do
  -- 5x5 = 25 Tasten mit Symbol + Label
  local M5 = modelA(2); M5.pages = { { n = "Gross", r = 5, c = 5, b = {} } }
  local keys = { "cam", "scene", "app", "home", "chat", "link", "timer", "star", "power", "lock", "folder", "text", "mic", "live", "rec", "play", "light" }
  for k = 1, 25 do
    local x, y = (k - 1) % 5, (k - 1) // 5
    M5.pages[1].b[k] = btn(y * 5 + x + 1, x, y, 1, 1, "T" .. k, keys[(k - 1) % #keys + 1], "3A3A44")
  end
  boot(M5, "25"); snap("12-25-tasten")
  ck(#rect_centers() == 25 and calls.maxItems <= 32, "25 Tasten, Eintraege <= 32")
  -- 36 Tasten (6x6): nicht alle passen
  local M6 = modelA(3); M6.pages = { { n = "Riesig", r = 6, c = 6, b = {} } }
  for k = 1, 36 do M6.pages[1].b[k] = btn(k, (k - 1) % 6, (k - 1) // 6, 1, 1, "Taste" .. k, "cam", "3A3A44") end
  boot(M6, "36"); snap("12-36-tasten")
  ck(#rect_centers() <= 31, "36 Tasten -> hoechstens 31 gezeichnet (" .. #rect_centers() .. ")")
  -- 8 grosse 32x32-Icons (8192 Pixel > 4096)
  local big = icon({ "FFFFFF", "00FFFF" }, function(x, y) return 1 end)
  local rows = {}
  for y = 1, 32 do local r = {}; for x = 1, 32 do r[x] = ((x + y) % 3 == 0) and "2" or "1" end; rows[y] = table.concat(r) end
  local M7 = modelA(4); M7.icons = { big = { p = { "FFFFFF", "00FFFF" }, d = rows } }
  M7.pages = { { n = "Pixel", r = 2, c = 4, b = {} } }
  for k = 1, 8 do M7.pages[1].b[k] = btn(k, (k - 1) % 4, (k - 1) // 4, 1, 1, "B" .. k, "big", "3A3A44") end
  boot(M7, "px"); snap("12-pixelbudget")
  ck(calls.maxPx <= 4096, "Pixelbudget eingehalten (" .. calls.maxPx .. ")")
  -- hohe/breite Raster: Symbol links + Label rechts bzw. schmale Zellen
  local M8 = modelA(5); M8.pages = { { n = "Zeilen", r = 4, c = 2, b = {} }, { n = "Schmal", r = 1, c = 6, b = {} }, { n = "Gross", r = 1, c = 1, b = {} } }
  local k8 = { "mic", "live", "rec", "play", "light", "cam", "scene", "power" }
  local l8 = { "Mikrofon", "Livestream", "Aufnahme", "Wiedergabe", "Licht", "Kamera", "Szene", "Ausschalten" }
  for k = 1, 8 do M8.pages[1].b[k] = btn(k, (k - 1) % 2, (k - 1) // 2, 1, 1, l8[k], k8[k], ({ "30A46C", "E5484D", "3A3A44", "0091FF" })[(k % 4) + 1]) end
  for k = 1, 6 do M8.pages[2].b[k] = btn(k, k - 1, 0, 1, 1, l8[k], k8[k], "3A3A44") end
  M8.pages[3].b[1] = btn(1, 0, 0, 1, 1, "Alles", "rec", "3A3A44")
  boot(M8, "w"); snap("12-4x2-horizontal")
  guard("on_swipe", "left"); snap("12-1x6-schmal")
  guard("on_swipe", "left"); snap("12-1x1-gross")
  -- defensive: kaputte Felder
  local D = { v = 2, seq = 7, snd = "x", pg = 99, st = "kaputt", icons = { kaputt = { p = "x", d = 5 }, schief = { p = { "ZZZZZZ", "FFFFFF" }, d = { "0101", "01" } },
      ok = { p = { "FFFFFF" }, d = { "11", "1G" } } },
    pages = { "keine Tabelle", { n = 5, r = "a", c = -2, b = { "x", { x = "a" }, { x = 99, y = 99 }, { x = 0, y = 0, w = 99, h = 99, l = 123, i = "schief", bg = "ZZ", fg = 7 },
      { x = 0, y = 0, l = "doppelt" }, { x = 1, y = 0, l = "Ä", i = "ok", bg = "123456", on = 1, oi = 5, ol = {} } } },
      { n = "Leer" }, { b = {} } } }
  boot(D, "def")
  ck(lastScene ~= nil, "defensives Modell gezeichnet")
  guard("on_swipe", "left"); guard("on_swipe", "left"); guard("on_swipe", "right"); guard("on_swipe", "left")
  guard("on_tap", 300, 100, nil); guard("on_tap", -5, 10000, nil)
  event({ k = "st", q = 7, o = { ["0"] = 5, [1] = {} }, f = "x", x = 5, m = "a" })
  event({ k = "nix" }); event({}); guard("on_event", "external.message", {}); guard("on_event", "external.message", { value = 5 })
  guard("on_event", "other", nil); guard("on_http", nil, nil, nil)
  snap("12-defensiv")
  -- Seite mit Seitenzahl 0
  guard("on_open"); guard("on_config")
  ck(true, "keine Fehler bei kaputten Feldern")
end

section("13 Modellwechsel behaelt Seite; Startseite pg")
do
  local P = modelA(); P.pg = 2
  boot(P, "pg")
  ck(status_text():find("Büro", 1, true), "Startseite pg=2 -> Seite 3: " .. status_text())
  local P2 = modelA(P.seq + 1); P2.pages = { P2.pages[1] }
  ck(wait_model(400), "Abruf"); answer(200, jencode(P2))
  ck(status_text():find("Streaming", 1, true), "Seite wird bei weniger Seiten begrenzt: " .. status_text())
end


section("13 Hochkant (hk=1)")
do
  local P = modelA(5); P.hk = 1
  P.pages[1].r, P.pages[1].c = 4, 2
  for _, b in ipairs(P.pages[1].b) do b.x, b.y, b.w, b.h = (b.n - 1) % 2, (b.n - 1) // 2, 1, 1 end
  local keep = {}
  for _, b in ipairs(P.pages[1].b) do if b.n <= 8 then keep[#keep + 1] = b end end
  P.pages[1].b = keep
  boot(P, "hk")
  ck(lastScene and lastScene.rotation == 0, "hochkant: rotation 0")
  local cs = rect_centers()
  ck(#cs == #keep, "hochkant: alle Tasten (" .. #cs .. "/" .. #keep .. ")")
  for _, c in ipairs(cs) do ck(c.r.x + c.r.w <= 320 and c.r.y + c.r.h <= 480, "hochkant: innerhalb 320x480") end
  T = T + 1000
  guard("on_tap", cs[1].x, cs[1].y, nil)
  ck(calls.requests[#calls.requests] and calls.requests[#calls.requests].body:find("|0|1|", 1, true), "hochkant: Tipp trifft Zelle 1")
  snap("13-hochkant")
end

section("14 Laufschrift und zweite Zeile")
do
  local P = modelA(7); P.hk = 1
  P.pages = { { n = "Musik", r = 5, c = 2, b = {
    { n = 1, x = 0, y = 0, w = 2, h = 1, l = "Daft Punk | One More Time (Radio Edit)", i = "", bg = "1DB954", fg = "FFFFFF", on = 0, sp = 40 },
    { n = 3, x = 0, y = 1, w = 2, h = 1, l = "Daft Punk\nOne More Time", i = "", bg = "1DB954", fg = "FFFFFF", on = 0, sp = 40 },
    { n = 5, x = 0, y = 2, w = 1, h = 1, l = "Sehr langer Text ohne Tempo", i = "", bg = "3A3A44", fg = "FFFFFF", on = 0 },
    { n = 7, x = 0, y = 3, w = 1, h = 2, l = "CPU 23\nRAM 61\nGPU 5", i = "mic", bg = "3A3A44", fg = "FFFFFF", on = 0 },
  } } }
  boot(P, "ticker")
  local tk, tx = {}, {}
  for _, it in ipairs(lastScene.items) do
    if it.type == "ticker" then tk[#tk + 1] = it.text end
    if it.type == "text" and it.y >= 30 then tx[#tx + 1] = it.text end
  end
  ck(tk[1] == "Daft Punk | One More Time (Radio Edit)", "zu langer Text laeuft als Ticker: " .. tostring(tk[1]))
  local two = 0
  for _, t in ipairs(tx) do if t == "Daft Punk" or t == "One More Time" then two = two + 1 end end
  ck(two == 2, "zweite Zeile gezeichnet (" .. table.concat(tx, ", ") .. ")")
  ck(#tk == 1, "ohne Tempo kein Ticker (" .. #tk .. ")")
  local cpu, ram, spr
  for _, it in ipairs(lastScene.items) do
    if it.text == "CPU 23" then cpu = it end
    if it.text == "RAM 61" then ram = it end
    if it.type == "sprite" then spr = it end
  end
  local gpu
  for _, it in ipairs(lastScene.items) do if it.text == "GPU 5" then gpu = it end end
  ck(spr and cpu and ram and gpu and spr.y < cpu.y and cpu.y < ram.y and ram.y < gpu.y, "Symbol und drei Zeilen untereinander")
  snap("14-laufschrift")
end

-- Optional: echtes Modell aus der PC-App (KD_MODEL=<datei>) – prüft den Vertrag App ⇄ Widget
do
  local path = os.getenv("KD_MODEL")
  if path then
    section("Echtes Modell aus der App: " .. path) OPS = {} LINES = {} REAL = true
    local fh = assert(io.open(path, "r")); local txt = fh:read("a"); fh:close()
    local M = jdecode(txt)
    boot(M, "echt")
    for pi = 0, #M.pages - 1 do
      local pg = M.pages[pi + 1]
      local valid = {}
      for _, b in ipairs(pg.b) do valid[b.n] = true end
      local cs = rect_centers()
      ck(#cs == #pg.b, "echt Seite " .. pi .. ": " .. #pg.b .. " Tasten gezeichnet (" .. #cs .. ")")
      for _, c in ipairs(cs) do
        local before = #calls.requests
        T = T + 250
        guard("on_tap", c.x, c.y, nil)
        local rq = calls.requests[#calls.requests]
        ck(#calls.requests == before + 1, "echt: Tipp sendet Anfrage")
        local s1, p1, n1 = (rq and rq.body or ""):match("^kd2|(%d+)|(%d+)|(%d+)|%d+$")
        ck(s1 == tostring(M.seq) and tonumber(p1) == pi and valid[tonumber(n1 or -1)], "echt: Body " .. tostring(rq and rq.body))
        relay_done(200)
      end
      snap("echt-seite-" .. (pi + 1))
      guard("on_swipe", "left")
    end
  end
end

section("Ergebnis")
local fh2 = io.open(OUT, "w")
if fh2 then fh2:write(jencode(scenes)); fh2:close() end
io.write(string.format("%d Pruefungen bestanden, %d fehlgeschlagen; max. Eintraege %d, max. Sprite-Pixel %d, main.lua %d Bytes\n",
  passes, fails, calls.maxItems or 0, calls.maxPx or 0, #src))
do local t={} for k,v in pairs(OPS or {}) do t[#t+1]=k.."="..v end table.sort(t) print("Max. Lua-Zeilen in main.lua je Ereignis: "..table.concat(t,", ")) end
if os.getenv("KD_PROF") then local t={} for l,c in pairs(LINES or {}) do t[#t+1]={l,c} end table.sort(t,function(a,b) return a[2]>b[2] end) for i=1,25 do if t[i] then print("Zeile "..t[i][1]..": "..t[i][2]) end end end
os.exit(fails == 0 and 0 or 1)
