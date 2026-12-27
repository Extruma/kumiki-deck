-- Kumiki Deck 0.3.9, MIT+Commons Clause (c) 2026 Extruma
-- Ausfuehrungslimit: Seite wird stueckweise aufgebaut (Plan, dann 2 Tasten je Ereignis).
local W,H,M,G,T0,RO=480,320,8,8,36,90
local S,F,ty,TB,TS=string,string.format,type,"table","string"
local m,page,stat,ob,ic,cur=nil,1,{l=0,r=0},nil,{},nil
local busy,busyAt,lastGet,nG,want,pq,rb=nil,0,-99999,0,false,{},nil
local fails,ofl,perr,stq,ljn=0,false,nil,nil,nil
local nid,hl,fx,msg,msgT,lastExt,lastMin=0,nil,nil,nil,0,-999999,-1
local function fl(a) return tonumber(F("%d",a-a%1)) end
local function iv(n) if ty(n)=="number" and n>-1e15 and n<1e15 then return fl(n) end return 0 end
local function mn(a,b) return a<b and a or b end
local function mx(a,b) return a>b and a or b end
local function now() return kumiki.millis() end
local function hv(b) if b>=97 then return b-87 elseif b>=65 then return b-55 end return b-48 end
local function okhex(s)
 if ty(s)~=TS or #s~=6 then return false end
 for i=1,6 do local v=hv(S.byte(s,i)) if v<0 or v>15 then return false end end
 return true
end
local function col(h,d) return "#"..S.upper(okhex(h) and h or d) end
local function rgb(c)
 local a,b,e,f,g,h=S.byte(c,2,7)
 return hv(a)*16+hv(b),hv(e)*16+hv(f),hv(g)*16+hv(h)
end
local MC={}
local function mix(c,t,p)
 local key=c..t..p if MC[key] then return MC[key] end
 local r,g,b=rgb(c)
 local r2,g2,b2=rgb(t)
 local v=F("#%02X%02X%02X",fl(r+(r2-r)*p/100),fl(g+(g2-g)*p/100),fl(b+(b2-b)*p/100))
 MC[key]=v
 return v
end
local function ulen(s) local k=0 for i=1,#s do local b=S.byte(s,i) if b<128 or b>=192 then k=k+1 end end return k end
local function utr(s,n)
 if #s<=n then return s end
 local k=0
 for i=1,#s do local b=S.byte(s,i)
  if b<128 or b>=192 then k=k+1 if k>n then return S.sub(s,1,i-1) end end end
 return s
end
local function str(s) return ty(s)==TS and s or "" end
local function note(t,ms) msg=t msgT=now()+(ms or 3500) end
-- Icon: Hex-Zeilen vom PC, Palette <= 15
local function icon(k)
 if ty(k)~=TS or k=="" or not m then return nil end
 local c=ic[k]
 if c~=nil then return c or nil end
 ic[k]=false
 local d=ty(m.icons)==TB and m.icons[k]
 if ty(d)~=TB or ty(d.d)~=TB or ty(d.p)~=TB or #d.d<1 or #d.d>32 then return nil end
 local pal,w={},#str(d.d[1])
 for i=1,mn(#d.p,15) do pal[i]=col(d.p[i],"FFFFFF") end
 for i=1,#d.d do if #str(d.d[i])~=w or w>32 then return nil end end
 if w<1 or #pal<1 then return nil end
 c={pal=pal,rows=d.d,w=w,h=#d.d}
 ic[k]=c
 return c
end
local function peek(k)
 local d=k~="" and m and ty(m.icons)==TB and m.icons[k]
 if ty(d)==TB and ty(d.d)==TB and ty(d.d[1])==TS then return #d.d[1],#d.d end
end
local function onof(b,p,n)
 local o=ob and (ob[tostring(p-1)] or ob[p-1])
 if ty(o)==TS then return S.byte(o,n)==49 end
 return b.on==1
end
local function pk(on,a,o) if on and ty(o)==TS and o~="" then return o end return str(a) end
-- Budget (PROTOCOL 3): <= 32 Eintraege, <= 4096 Sprite-Pixel je Szene
local function fit(it)
 local n,px=1,0
 for _,v in ipairs(it) do
  n=n+1+#v.ls
  if v.ik then n=n+1 px=px+v.sw*v.sh end
 end
 if n<=32 and px<=4096 then return end
 it.cut=true
 if n>32 then for _,v in ipairs(it) do if v.ik then n=n-#v.ls v.ls={} end end end
 for i=#it,1,-1 do if n<=32 and px<=4096 then return end local v=it[i] if v.ik then px=px-v.sw*v.sh n=n-1 v.ik=nil end end
 for i=#it,1,-1 do if n<=32 then return end local v=it[i] n=n-#v.ls v.ls={} end
 while #it>0 and n>32 do table.remove(it) n=n-1 end
end
-- Plan stueckweise: g = {pg,C,R,cw,ch,xo,yo,it,occ,j}
-- Inhalt einer Taste fuer den Zustand on (Label, 2. Zeile, Symbol, Farben)
-- Label in Zeilen (Trennzeichen \n, hoechstens 4)
local function lines(t)
 local r,a={},1
 for i=1,#t+1 do if (i>#t or S.byte(t,i)==10) and #r<4 then if i>a then r[#r+1]=S.sub(t,a,i-1) end a=i+1 end end
 return r
end
-- Inhalt einer Taste fuer den Zustand on (Zeilen, Symbol, Farben)
local function fill(v,on)
 local b=v.b
 local ik=pk(on,b.i,b.oi)
 local sw,sh=peek(ik)
 v.on,v.ls,v.ik,v.sw,v.sh,v.bg,v.fg=on,lines(utr(pk(on,b.l,b.ol),100)),sw and ik or nil,sw,sh,pk(on,b.bg,b.obg),pk(on,b.fg,b.ofg)
 return v
end
local function pinit(p)
 local pg=ty(m.pages[p])==TB and m.pages[p] or {}
 local R,C=mx(iv(pg.r),1),mx(iv(pg.c),1)
 local cw=fl((W-2*M-(C-1)*G)/C)
 local ch=fl((H-T0-M-(R-1)*G)/R)
 return {b=ty(pg.b)==TB and pg.b or {},R=R,C=C,cw=cw,ch=ch,
  xo=M+fl((W-2*M-(C*cw+(C-1)*G))/2),yo=T0+fl((H-T0-M-(R*ch+(R-1)*G))/2),it={},occ={},j=1,p=p}
end
local function ppart(g,k)
 local C,R,occ,it=g.C,g.R,g.occ,g.it
 while k>0 and g.j<=#g.b do
  local b=g.b[g.j]
  g.j,k=g.j+1,k-1
  if ty(b)==TB then
   local x,y=iv(b.x),iv(b.y)
   local w,h=mx(iv(b.w),1),mx(iv(b.h),1)
   if x>=0 and y>=0 and x<C and y<R then
    w,h=mn(w,C-x),mn(h,R-y)
    local free=true
    for yy=y,y+h-1 do for xx=x,x+w-1 do if occ[yy*C+xx] then free=false end end end
    if free then
     for yy=y,y+h-1 do for xx=x,x+w-1 do occ[yy*C+xx]=true end end
     local n=y*C+x+1
     it[#it+1]=fill({b=b,n=n,x=g.xo+x*(g.cw+G),y=g.yo+y*(g.ch+G),w=w*g.cw+(w-1)*G,h=h*g.ch+(h-1)*G},onof(b,g.p,n))
    end
   end
  end
 end
 if g.j>#g.b then fit(it) return true end
end
local function lfit(t,aw,big)
 local n=#t
 if big and n*39<=aw*2 then return 3,t end
 if n*13<=aw then return 2,t end
 if n*13<=aw*2 then return 1,t end
 local k=fl(aw*2/13)
 if k<1 then return nil end
 return 1,utr(t,k)
end
local function cell(v,out)
 out[1]={type="rect",x=v.x,y=v.y,w=v.w,h=v.h,color=col(v.bg,"3A3A44")}
 local fg,sym,x,y,w,h=col(v.fg,"FFFFFF"),v.ik and icon(v.ik),v.x,v.y,v.w,v.h
 local sp=iv(v.b.sp)
 local function txt(t,s,k,tx,ty) out[#out+1]=k and {type="ticker",x=x+2,y=ty,w=w-4,size=2,text=t,speed=sp,pause=1500,color=fg} or {type="text",x=tx or x+fl((w-#t*13*s/2)/2),y=ty,size=s,text=t,color=fg} end
 -- Zeilen: passt eine nicht und ist ein Laufschrift-Tempo gesetzt, laeuft sie durch
 local T,L,ls={},0,v.ls
 for _,t in ipairs(ls) do
  local s,u,k=2,t,true
  if not (sp>0 and #t*13>w-4) then s,u=lfit(t,w-4,not sym and #ls==1 and h>=80) k=nil end
  if s then T[#T+1]={u,s,k} L=L+s*8+2 end
 end
 local function put(top) for _,q in ipairs(T) do txt(q[1],q[2],q[3],nil,top) top=top+q[2]*8+2 end end
 if not sym then put(y+fl((h-L+2)/2)) return end
 local cap=fl(mn(w,h)*17/20/mx(sym.w,sym.h))
 local sv=mn(mn(fl((w-4)/sym.w),fl((h-6-L)/sym.h)),cap)
 local sh=mn(fl((h-6)/sym.h),5)
 if #T==1 and not T[1][3] and w>=2*h and sh>=1 then
  local ls2,lt2=lfit(ls[1],w-8-sym.w*sh-8)
  if ls2 then
   local gx=x+fl((w-sym.w*sh-8-fl(#lt2*13*ls2/2))/2)
   out[#out+1]={type="sprite",x=gx,y=y+fl((h-sym.h*sh)/2),scale=sh,palette=sym.pal,frames={sym.rows}}
   txt(lt2,ls2,nil,gx+sym.w*sh+8,y+fl((h-ls2*8)/2))
   return
  end
 end
 if sv<1 then put(y+fl((h-L+2)/2)) return end
 local top=y+fl((h-sym.h*sv-L)/2)
 out[#out+1]={type="sprite",x=x+fl((w-sym.w*sv)/2),y=top,scale=sv,palette=sym.pal,frames={sym.rows}}
 put(top+sym.h*sv+2)
end
-- Statuszeile wie in der App: links LIVE/REC (rot), Mitte Profil | Seite oder Meldung, rechts Uhrzeit
local function status(I,k)
 local d,e=kumiki.datetime()
 if msg and now()<msgT then e=msg elseif perr then e=perr elseif not m then e="Modell fehlt" elseif ofl then e="PC offline" end
 local pg=m and m.pages[page]
 local ct=e or (m and str(m.pn)~="" and m.pn.." | " or "")..(pg and str(pg.n) or "")
 local tm=d and F("%02d:%02d",iv(d.hour),iv(d.min)) or ""
 local ind=(stat.l==1 and "LIVE " or "")..(stat.r==1 and "REC" or "")
 if k>29 then ct,ind,tm=ind..ct.."  "..tm,"","" end
 local s,c,n=3
 repeat s=s-1 c=fl(13*s/2) n=fl((W-2*M)/c)-2*mx(#ind,#tm)-2 until s<2 or ulen(ct)<=n
 ct=utr(ct,n)
 local y=18-4*s
 local function t(x,v,k) if v~="" then I[#I+1]={type="text",x=x,y=y,size=s,text=v,color=k or "text"} end end
 t(M,ind,"#FF6B6B")
 t(fl((W-ulen(ct)*c)/2),ct,e and "#FF6B6B")
 t(W-M-#tm*c,tm)
end
-- Seiten-Cache pc[seite]={it,cc}; aktuelle Seite zuerst, dann die uebrigen im Hintergrund
local cc,cpg,nb,need,pc,allb={},1,nil,true,{},false
local function step(k)
 if need then need,pc,nb,allb=false,{},nil,false end
 if not m then return end
 if not nb then
  local t=not pc[page] and page
  if not t then for p=1,#m.pages do if not pc[p] then t=p break end end end
  if not t then allb=true return end
  nb={pg=t}
 end
 if not nb.it then
  nb.g=nb.g or pinit(nb.pg)
  if ppart(nb.g,6) then nb.it=nb.g.it nb.cc={} nb.i=1 end
  return
 end
 while k>0 and nb.i<=#nb.it do local o={} cell(nb.it[nb.i],o) nb.cc[nb.i]=o nb.i=nb.i+1 k=k-1 end
 if nb.i>#nb.it then pc[nb.pg]={nb.it,nb.cc} nb=nil end
end
local function draw()
 step(2)
 local e=pc[page]
 if e then cur,cc,cpg=e[1],e[2],page end
 local I,k={},0
 if cur then for i=1,#cur do k=k+#cc[i] end end
 status(I,k)
 if m and cur then
  for i,v in ipairs(cur) do
   local o=cc[i]
   local r,c=o[1],nil
   if hl and hl.p==cpg and hl.n==v.n then c=mix(r.color,"#FFFFFF",38)
   elseif fx and fx.p==cpg and fx.n==v.n then c=mix(r.color,fx.ok and "#30A46C" or "#E5484D",60) end
   I[#I+1]=c and {type="rect",x=r.x,y=r.y,w=r.w,h=r.h,color=c} or r
   for j=2,#o do I[#I+1]=o[j] end
  end
 else
  I[#I+1]={type="text",x=M,y=120,size=3,text="Lade ...",color="text"}
 end
 kumiki.canvas({rotation=RO,items=I})
end
local function fetch(t)
 lastGet,want=t,false
 local ok=kumiki.local_get("model")
 if ok then busy,busyAt="model",t pq[#pq+1]="m"
 else
  fails=fails+1
  ofl=true
  nG=t+15000
  draw()
 end
end
local function pump()
 local t=now()
 if busy or #pq>0 then return end
 if (want or t>=nG) and t-lastGet>=5200 then fetch(t) end
end
local function gotModel(status,body,err)
 local t=now()
 local d=nil
 if not err and status==200 and body then d=kumiki.json(body) end
 if ty(d)~=TB or ty(d.pages)~=TB or #d.pages<1 then
  fails=fails+1
  ofl=true
  perr=(status==401 or status==403) and "PC-Token falsch" or nil
  nG=t+(fails<3 and 10000 or 30000)
  draw()
  return
 end
 local first=m==nil
 if not (m and iv(m.seq)==iv(d.seq)) then ic={} end
 need=true
 m,fails,ofl,perr=d,0,false,nil
 local hk=iv(d.hk)==1
 if (W<H)~=hk then W,H,RO=H,W,hk and 0 or 90 need=true end
 nG=t+((t-lastExt<180000) and 300000 or 60000)
 if first then page,ljn=iv(d.pg)+1,d.jn elseif d.jn~=ljn then ljn=d.jn page=iv(d.j)+1 end
 if page<1 or page>#d.pages then page=1 end
 if not (stq and stq>iv(d.seq)) then
  ob=nil
  if ty(d.st)==TB then stat={l=iv(d.st.l),r=iv(d.st.r)} end
 end
end
-- Geaenderte an/aus-Bits: nur betroffene Tasten neu bauen (sofortige Rueckmeldung)
local function upd(o)
 local ch=false
 for k,bits in pairs(o) do if not ob or ob[k]~=bits then ch=true end end
 ob=o
 if not ch then return end
 for p,e in pairs(pc) do
  if e[1].cut then pc[p]=nil else
   for i,v in ipairs(e[1]) do
    local on=onof(v.b,p,v.n)
    if on~=v.on then
     fill(v,on)
     local c={} cell(v,c) e[2][i]=c
    end
   end
  end
 end
 if not pc[page] then need=true end
end
local function apply(d)
 if d.k=="rl" then want=true return end
 if d.k~="st" then return end
 if m and d.q~=nil then
  local q,sq=iv(d.q),iv(m.seq)
  if q~=sq then want=true end
  if q<sq then return end
 end
 stq=d.q~=nil and iv(d.q) or stq
 for _,k in ipairs({"l","r"}) do if d[k]~=nil then stat[k]=iv(d[k]) end end
 if ty(d.o)==TB then upd(d.o) end
 if d.jn~=nil and d.jn~=ljn and m then ljn=d.jn local p=iv(d.j)+1 if p>=1 and p<=#m.pages then page,hl=p,nil end end
 if ty(d.f)==TB and d.f[2] then
  fx={p=iv(d.f[1])+1,n=iv(d.f[2]),ok=iv(d.f[3])==1,t=now()+1500}
 end
 if ty(d.x)==TS and d.x~="" then note(utr(d.x,40),4000) end
end
-- Zeitlimit 50 ms je Callback: das Modell hier nur ablegen, JSON-Lesen erst im naechsten on_tick
function on_http(status,body,err)
 local what=table.remove(pq,1)
 local ok=not err and status==200 and ty(body)==TS
 if ok and S.sub(body,1,5)=='{"v":' then what="m" end
 if what=="m" then
  busy=nil
  if ok then rb=body else gotModel(status,nil,err) end
  return
 end
 local d=ok and kumiki.json(body)
 if ty(d)==TB then hl=nil apply(d) draw()
 else
  note((status==401 or status==403) and "PC-Token falsch" or "PC antwortet nicht")
  hl=nil draw()
 end
 pump()
end
function on_tap(x,y,id)
 if not m or not cur then return end
 for _,v in ipairs(cur) do
  if x>=v.x-4 and x<v.x+v.w+4 and y>=v.y-4 and y<v.y+v.h+4 then
   hl={p=cpg,n=v.n,t=now()+1500}
   if m.snd==1 and kumiki.get("sound")~=false then kumiki.tone(1800,20) end
   nid=nid+1
   local ok,e=kumiki.local_post("press",F("kd2|%d|%d|%d|%d",iv(m.seq),cpg-1,v.n,nid))
   if ok then pq[#pq+1]="p" else note(utr(str(e),40)) end
   draw()
   return
  end
 end
end
function on_swipe(dir)
 if not m or #m.pages<2 then return end
 page=page+(dir=="left" and 1 or -1)
 page=(page-1)%#m.pages+1
 hl=nil
 draw()
end
function on_event(name,data)
 if name~="external.message" or ty(data)~=TB or ty(data.value)~=TS then return end
 local d=kumiki.json(data.value)
 if ty(d)~=TB then return end
 lastExt=now()
 apply(d)
 draw()
 pump()
end
function on_tick()
 if rb then local b=rb rb=nil gotModel(200,b) return end
 local t=now()
 local dirty=false
 if hl and t>=hl.t then hl=nil dirty=true end
 if fx and t>=fx.t then fx=nil dirty=true end
 if msg and t>=msgT then msg=nil dirty=true end
 local d=kumiki.datetime()
 local mi=d and iv(d.hour)*60+iv(d.min) or -1
 if mi~=lastMin then lastMin=mi dirty=true end
 if m and (need or not allb) then dirty=true end
 if busy and t-busyAt>25000 then
  fails=fails+1 ofl=true nG=t+15000
  busy,pq=nil,{}
  dirty=true
 end
 if dirty then draw() end
 pump()
end
function on_start() draw() pump() end
function on_config() want=true need=true draw() pump() end
function on_open() want=true draw() pump() end
