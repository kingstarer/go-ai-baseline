# -*- coding: utf-8 -*-
"""风格二「得到/罗振宇年度演讲」预览+布局导出 baseline(图+矢量混排)。
封面/章节/收尾=实拍图(轻模糊1.5+左重右轻压暗,烤成底图);正文=深色矢量(渐变+光晕+胶囊+大字)。
photo 页底图烤成 PNG,preview 与 keynote_make 共用同一张底图;矢量页渐变+光晕。导出 JSON 供 make 1:1 落地。

【需要 5 张图】放本目录,文件名固定:cover.jpg / sec1.jpg / sec2.jpg / sec3.jpg / end.jpg
  选图铁律(得到经验):简洁单主体、留白多、暗调,别用满屏代码/城市这种高细节图(会抢字)。咖啡/桌面/光斑/抽象/天际线都好。
  取占位图示例(免费可换):
    curl -sSL -o cover.jpg "https://loremflickr.com/1600/900/coffee,desk,dark,minimal"
  ★ 版权:loremflickr 是 Flickr 混合授权,正式给公司用前务必换成正版图(Unsplash/Pexels 免费商用)或自有图,脚本只认文件名。
真实得到要点:暗底大字高对比、字号分层级、正文偏上、文字不过度精简(便于截图二次传播)。
用法:复制 keynote_preview.py / keynote_make.py + 5 张图到 scratchpad,改文案,先跑本脚本自检再跑 make。"""
import json, os
from PIL import Image, ImageDraw, ImageFont, ImageFilter
DIR=os.path.dirname(os.path.abspath(__file__))
OUT=DIR+r'\keynote_preview.png'; JOUT=DIR+r'\keynote_layout.json'
SC=2; W,H=1333,750; GAP=40; FD=r'C:\Windows\Fonts'
def F(n,s): return ImageFont.truetype(rf'{FD}\{n}',int(s*SC))
YHB=lambda s: F('msyhbd.ttc',s); YH=lambda s: F('msyh.ttc',s)
BG_TL=(24,38,66); BG_TR=(14,22,40); BG_BL=(11,16,28); BG_BR=(6,9,16)
INK=(238,242,248); GOLD=(246,196,83); TEAL=(53,208,196); CORAL=(255,106,90)
MUTE=(126,139,162); DIM=(72,85,112); CHIPTX=(11,14,22); PANEL=(24,37,64); PANEL_E=(54,72,104)
def X(v): return int(round(v*SC))
def grad():
    g=Image.new('RGB',(2,2)); g.putpixel((0,0),BG_TL); g.putpixel((1,0),BG_TR); g.putpixel((0,1),BG_BL); g.putpixel((1,1),BG_BR)
    return g.resize((W*SC,H*SC),Image.BICUBIC).convert('RGBA')
def bake(src,name):
    im=Image.open(DIR+'\\'+src); tw,th=W*SC,H*SC; iw,ih=im.size; s=max(tw/iw,th/ih)
    im=im.resize((int(iw*s),int(ih*s)),Image.LANCZOS); x=(im.size[0]-tw)//2; y=(im.size[1]-th)//2
    img=im.crop((x,y,x+tw,y+th)).convert('RGB').filter(ImageFilter.GaussianBlur(radius=1.5*SC)).convert('RGBA')  # 轻模糊,仍认得出内容
    ov=Image.new('RGBA',img.size,(0,0,0,0)); d=ImageDraw.Draw(ov)
    for cx in range(img.size[0]):
        t=cx/img.size[0]; a=int(198*(1-t)+108*t); d.line([(cx,0),(cx,img.size[1])],fill=(6,9,16,a))   # 左重右轻压暗,托住左侧大字
    img.alpha_composite(ov)
    bt=Image.new('RGBA',img.size,(0,0,0,0)); d=ImageDraw.Draw(bt)
    for cy in range(img.size[1]):
        t=cy/img.size[1]; a=int(max(0,(t-0.55)/0.45)*100); d.line([(0,cy),(img.size[0],cy)],fill=(6,9,16,a))
    img.alpha_composite(bt); img.convert('RGB').save(DIR+'\\'+name); return img

ALL=[]; cur=None
def page_vec():
    global cur; img=grad(); cur={'bg':{'type':'vector'},'ops':[]}; ALL.append(cur); return img,ImageDraw.Draw(img)
def page_photo(src,name):
    global cur; img=bake(src,name).copy(); cur={'bg':{'type':'photo','file':name},'ops':[]}; ALL.append(cur); return img,ImageDraw.Draw(img)
def rec(o): cur['ops'].append(o)
def glow(img,cx,cy,R,rgb,amax):
    lay=Image.new('RGBA',img.size,(0,0,0,0)); dd=ImageDraw.Draw(lay); st=46
    for i in range(st,0,-1):
        r=R*i/st; a=int(amax*((st-i)/st)**1.5); dd.ellipse([X(cx-r),X(cy-r),X(cx+r),X(cy+r)],fill=(rgb[0],rgb[1],rgb[2],a))
    img.alpha_composite(lay); rec({'op':'glow','cx':cx,'cy':cy,'R':R,'rgb':list(rgb),'a':amax})
def wm(img,x,y,s,size,rgb,alpha):
    lay=Image.new('RGBA',img.size,(0,0,0,0)); ImageDraw.Draw(lay).text((X(x),X(y)),s,font=YHB(size),fill=(rgb[0],rgb[1],rgb[2],alpha))
    img.alpha_composite(lay); rec({'op':'wm','x':x,'y':y,'s':s,'size':size,'rgb':list(rgb),'a':alpha})
def _tw(d,s,size,reg): return d.textlength(s,font=(YH(size) if reg else YHB(size)))/SC
def tx(d,x,y,s,size,fill,reg=False):
    d.text((X(x),X(y)),s,font=(YH(size) if reg else YHB(size)),fill=fill); rec({'op':'text','x':x,'y':y,'s':s,'size':size,'rgb':list(fill),'reg':reg}); return x+_tw(d,s,size,reg)
def rule(d,x,y,w,color,h=4): d.rectangle([X(x),X(y),X(x+w),X(y+h)],fill=color); rec({'op':'rect','b':[x,y,x+w,y+h],'rgb':list(color)})
def rrect(d,b,fill=None,outline=None,w=1.4,r=12):
    d.rounded_rectangle([X(b[0]),X(b[1]),X(b[2]),X(b[3])],radius=X(r),fill=fill,outline=outline,width=max(1,X(w)))
    rec({'op':'rrect','b':b,'rgb':list(fill) if fill else None,'r':r,'outline':list(outline) if outline else None,'w':w})
def chip(d,x,y,s,size,fill=GOLD,tcol=CHIPTX):
    w=_tw(d,s,size,False); padx=size*0.36; pady=size*0.22
    rrect(d,[x,y-pady,x+w+2*padx,y+size+pady*0.55],fill=fill,r=size*0.26); tx(d,x+padx,y,s,size,tcol); return x+w+2*padx
def lab(d,x,y,s,tick=GOLD): tx(d,x,y,s,14,MUTE,reg=True); rule(d,x,y+30,30,tick,3)
def pg(d,i):
    s=f'{i:02d} / 14'; x=1270-_tw(d,s,11,True); tx(d,x,712,s,11,MUTE,reg=True)
def section(d,no,title,teaser):
    tx(d,100,236,no,15,GOLD); tx(d,100,300,title,54,INK); rule(d,104,406,180,GOLD,5); tx(d,104,430,teaser,22,(196,205,222),reg=True)

P=[]
# 1 封面(图)
img,d=page_photo('cover.jpg','proc_cover.png')
tx(d,100,150,'年度演讲 · 研发专场　2026',14,MUTE,reg=True); rule(d,100,180,30,GOLD,3)
tx(d,100,300,'还需要程序员吗?',60,INK); rule(d,104,406,150,GOLD,5)
x=tx(d,104,426,'—— 一场关于 ',25,MUTE,reg=True); x=tx(d,x,426,'饭碗',25,GOLD); tx(d,x,426,' 的冷静对话',25,MUTE,reg=True); P.append(img)
# 2 章节一(图)
img,d=page_photo('sec1.jpg','proc_s1.png'); section(d,'第一章','先把话说清楚','AI 到底动了程序员什么奶酪?'); P.append(img)
# 3 结论(矢量)
img,d=page_vec(); glow(img,1060,250,430,GOLD,55); lab(d,100,120,'先说结论')
tx(d,100,250,'需要。',64,INK); x=tx(d,100,390,'但不是 ',48,INK); x=chip(d,x,390,'原来那批',48); tx(d,x+6,390,'。',48,INK); pg(d,3); P.append(img)
# 4 三四成(矢量)
img,d=page_vec(); glow(img,430,430,520,GOLD,68); wm(img,1010,250,'%',430,GOLD,24)
tx(d,100,250,'写代码,只占工程师工作的',28,MUTE,reg=True); tx(d,92,300,'三四成',150,GOLD); tx(d,104,556,'剩下的七成,才是真功夫。',34,INK); pg(d,4); P.append(img)
# 5 成本冰山(矢量)
img,d=page_vec(); glow(img,300,300,360,TEAL,34); glow(img,1040,300,360,CORAL,30); lab(d,100,110,'成本的冰山')
rule(d,666,210,1.4,DIM,290)
tx(d,120,230,'你看得见的',24,MUTE,reg=True); tx(d,120,278,'写代码',50,INK); rule(d,124,352,90,TEAL,4); tx(d,120,390,'冰山一角,最便宜。',24,MUTE,reg=True)
tx(d,720,230,'你看不见的',24,MUTE,reg=True); tx(d,720,278,'维护 · 背锅 · 担责',38,INK); rule(d,724,352,90,CORAL,4); tx(d,720,390,'水面之下,最贵。',24,MUTE,reg=True)
rrect(d,[100,548,1233,620],fill=PANEL,outline=PANEL_E,r=12)
x=tx(d,128,565,'AI 砍掉便宜的那段,却抬高了 ',26,INK,reg=True); tx(d,x,565,'最贵的几段。',26,CORAL); pg(d,5); P.append(img)
# 6 章节二(图)
img,d=page_photo('sec2.jpg','proc_s2.png'); section(d,'第二章','谁危险,谁值钱','同样写代码,有人贬值,有人升值。'); P.append(img)
# 7 便宜vs问题(矢量)
img,d=page_vec(); glow(img,680,360,520,GOLD,40); wm(img,86,120,'“',230,GOLD,60)
tx(d,150,320,'便宜的不是答案,',50,INK); x=tx(d,150,400,'值钱的是 ',50,INK); xx=tx(d,x,400,'问题',50,GOLD); tx(d,xx,400,'。',50,INK)
rule(d,x,478,_tw(d,'问题',50,False),GOLD,5); pg(d,7); P.append(img)
# 8 一个真事(矢量)
img,d=page_vec(); glow(img,1080,250,380,TEAL,34); chip(d,100,116,'一个真事',18,GOLD); rule(d,100,225,7,GOLD,245)
tx(d,140,235,'报警上报了,前端却不显示。',32,INK); tx(d,140,300,'AI 顺着链路一路查 ——',32,INK)
x=tx(d,140,368,'不是代码错,是 ',36,INK); tx(d,x,368,'设备报的值。',36,TEAL); tx(d,140,440,'省下我们半天瞎找。',26,MUTE,reg=True); pg(d,8); P.append(img)
# 9 扎心(矢量)
img,d=page_vec(); glow(img,1050,250,460,CORAL,58); lab(d,100,120,'扎心的真话',tick=CORAL)
tx(d,100,290,'真正危险的,是——',34,INK); tx(d,100,360,'只会照着说明书敲代码的人',46,CORAL); tx(d,104,452,'这是真失业,不是「转型」能盖过去的。',26,MUTE,reg=True); pg(d,9); P.append(img)
# 10 代码vs判断(矢量)
img,d=page_vec(); glow(img,980,420,420,GOLD,40)
x=tx(d,100,270,'代码 ',40,DIM); x=tx(d,x,278,'越来越 ',34,MUTE,reg=True); tx(d,x,270,'不值钱',40,DIM)
x=tx(d,100,360,'判断 ',64,INK); x=tx(d,x,382,'越来越 ',40,MUTE,reg=True); tx(d,x,352,'值钱',74,GOLD); pg(d,10); P.append(img)
# 11 章节三(图)
img,d=page_photo('sec3.jpg','proc_s3.png'); section(d,'第三章','往大了说','跳出饭碗,看看这事的真正含义。'); P.append(img)
# 12 没人知道(矢量)
img,d=page_vec(); glow(img,520,380,520,GOLD,52)
tx(d,100,270,'五年、十年后会怎样?',36,INK); tx(d,96,340,'没人知道。',74,GOLD); tx(d,104,490,'别赌一头,给自己留条回头路。',28,MUTE,reg=True); pg(d,12); P.append(img)
# 13 升华(矢量)
img,d=page_vec(); glow(img,666,380,640,TEAL,46)
tx(d,100,225,'蒸汽机、电、计算机……',28,MUTE,reg=True); tx(d,100,295,'每次工具变强,被淘汰的,',40,INK)
x=tx(d,100,370,'从来不是人,是 ',44,INK); tx(d,x,370,'旧的干活方式。',44,GOLD); pg(d,13); P.append(img)
# 14 收尾(图,峰终)
img,d=page_photo('end.jpg','proc_end.png')
tx(d,100,238,'AI 负责回答,',44,INK); x=tx(d,100,308,'我们负责 ',50,INK); x=chip(d,x,306,'出题',50); tx(d,x+6,308,'。',50,INK)
rule(d,104,408,180,GOLD,5)
x=tx(d,104,432,'还需要程序员吗? ',24,(196,205,222),reg=True); x=tx(d,x,432,'需要',24,GOLD); tx(d,x,432,' —— 会和 AI 一起出题的人。',24,(196,205,222),reg=True)
tx(d,104,700,'谢谢',13,MUTE,reg=True); s='研发团队 · 2026'; tx(d,1233-_tw(d,s,13,True),700,s,13,MUTE,reg=True); P.append(img)

th=H*len(P)+GAP*(len(P)-1); canvas=Image.new('RGB',(W,th),(255,255,255))
for i,p in enumerate(P): canvas.paste(p.convert('RGB').resize((W,H),Image.LANCZOS),(0,i*(H+GAP)))
canvas.save(OUT)
json.dump({'W':W,'H':H,'corners':[BG_TL,BG_TR,BG_BL,BG_BR],'pages':ALL},open(JOUT,'w',encoding='utf-8'))
print('saved',OUT,canvas.size,'|',len(ALL),'pages')
