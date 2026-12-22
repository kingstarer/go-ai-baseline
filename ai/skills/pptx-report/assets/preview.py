# -*- coding: utf-8 -*-
"""雅版汇报 PPTX —— JSON 驱动的 Pillow 自检渲染器（单一数据源:读 content.json,文案只写一份）。
坐标:1 逻辑像素 = 0.01 英寸,画布 1333x750 ↔ 13.333x7.5in,与 make_pptx.py 1:1。
用法:复制到 scratchpad,改 content.json 的文案/页型 → 跑本脚本 → 逐页 Read pages 目录的 pNN.png 自检(别拼长图)。
每种页型一个 render_*;peak=破格峰页(浅底大字、无页眉脚、与深底收尾页区分)。"""
import json, os
from PIL import Image, ImageDraw, ImageFont

HERE = os.path.dirname(os.path.abspath(__file__))
DATA = os.path.join(HERE, 'content.json')
OUTDIR = os.path.join(HERE, 'pages')   # 单页导出目录;逐页 Read 自检,别拼长图

SC = 1.2   # 自检够看清中文查溢出即可;越低越省 Read 图的 token(不再默认导出交付配图)
W, H = 1333, 750
FD = r'C:\Windows\Fonts'

def f(name, size): return ImageFont.truetype(rf'{FD}\{name}', int(size*SC))
YH   = lambda s: f('msyh.ttc', s)
YHB  = lambda s: f('msyhbd.ttc', s)
DENG = lambda s: f('Deng.ttf', s)

BG=(238,241,246); CARD=(255,255,255); EDGE=(224,229,238); SHADOW=(214,219,230)
INK=(23,36,63); BODY=(92,108,135); MUTE=(148,166,196); NAVY=(14,26,51)
TEAL=(14,141,128); TEALBR=(55,211,199); GOLD=(211,154,60)
ICON_T=(232,246,243); ICON_G=(251,239,217); NAVYTX=(210,226,244); REDINK=(170,72,52)
DIM=(46,62,98); WHITE=(255,255,255)

def X(v): return int(v*SC)

def text(d,pos,s,font,fill,ls=1.28,max_w=None,align='l'):
    px,py=X(pos[0]),X(pos[1])
    if max_w:
        mw=X(max_w); lines=[]; cur=''
        for ch in s:
            if ch=='\n': lines.append(cur); cur=''; continue
            if d.textlength(cur+ch,font=font)<=mw: cur+=ch
            else: lines.append(cur); cur=ch
        if cur: lines.append(cur)
    else: lines=s.split('\n')
    asc,desc=font.getmetrics(); lh=int((asc+desc)*ls)
    for ln in lines:
        w=d.textlength(ln,font=font)
        ox = px-w if align=='r' else px-w/2 if align=='c' else px
        d.text((ox,py),ln,font=font,fill=fill); py+=lh
    return py/SC

def rrect(d,b,fill=None,outline=None,w=1,r=12):
    d.rounded_rectangle([X(b[0]),X(b[1]),X(b[2]),X(b[3])],radius=X(r),fill=fill,outline=outline,width=max(1,X(w)))

def line(d,p1,p2,fill,w=1):
    d.line([X(p1[0]),X(p1[1]),X(p2[0]),X(p2[1])],fill=fill,width=max(1,X(w)))

def circle(d,cx,cy,rad,fill=None):
    d.ellipse([X(cx-rad),X(cy-rad),X(cx+rad),X(cy+rad)],fill=fill)

def card(d,b,fill=CARD,edge=EDGE,r=12):
    rrect(d,[b[0]+4,b[1]+5,b[2]+4,b[3]+5],fill=SHADOW,r=r)
    rrect(d,b,fill=fill,outline=edge,w=1.4,r=r)

def header(d,sec,title):
    text(d,(72,52),sec,YHB(13),TEAL)
    text(d,(70,80),title,YHB(29),INK)
    line(d,(72,130),(132,130),GOLD,4)

def footer(d,no,total,meta):
    line(d,(70,700),(1263,700),EDGE,1)
    text(d,(70,710),meta['footer'],DENG(11),MUTE)
    text(d,(1263,710),f'{no:02d} / {total:02d}',DENG(11),MUTE,align='r')

def numchip(d,cx,cy,idx,gold=False):
    circle(d,cx,cy,30,fill=ICON_G if gold else ICON_T)
    text(d,(cx,cy-15),f'{idx:02d}',YHB(20),GOLD if gold else TEAL,align='c')

def infocard(d,top,idx,lead,desc):
    card(d,[70,top,1263,top+120])
    numchip(d,138,top+60,idx,gold=(idx%2==0))
    text(d,(196,top+24),lead,YHB(18),INK)
    text(d,(196,top+58),desc,DENG(14),BODY,ls=1.3,max_w=1030)

def banner(d,txt,style):
    if style=='navy':
        rrect(d,[70,584,1263,648],fill=NAVY,r=12); text(d,(666,602),txt,YHB(15),TEALBR,align='c')
    else:
        rrect(d,[70,584,1263,648],fill=ICON_T,r=12); text(d,(666,602),txt,DENG(14),TEAL,align='c')

# ===== 各页型 =====
def render_cover(d,pg,no,total,meta):
    rrect(d,[978,150,1300,470],fill=NAVY,r=20)
    for bx,by,s,c in [(1180,120,46,TEALBR),(1245,250,30,GOLD),(1010,430,30,TEALBR),(940,210,22,GOLD)]:
        rrect(d,[bx,by,bx+s,by+s],fill=c,r=6)
    text(d,(72,188),pg['kicker'],YHB(15),TEAL)
    text(d,(70,238),pg['title'],YHB(52),INK)
    text(d,(74,338),pg['subtitle'],DENG(25),BODY)
    line(d,(74,402),(360,402),GOLD,4)
    text(d,(74,424),pg['tagline'],DENG(17),MUTE)
    rrect(d,[70,540,880,600],fill=ICON_G,r=10)
    text(d,(92,560),pg['note'],DENG(13),GOLD)
    line(d,(70,694),(1263,694),EDGE,1)
    text(d,(70,706),meta['author'],DENG(12),MUTE)
    text(d,(1263,706),meta['date'],DENG(12),MUTE,align='r')

def render_statement(d,pg,no,total,meta):
    header(d,pg['sec'],pg['title'])
    card(d,[70,176,1263,266])
    text(d,(666,202),pg['claim'],YHB(21),INK,align='c')
    card(d,[70,288,660,600])
    text(d,(98,314),pg['left']['head'],YHB(17),INK); line(d,(98,350),(150,350),GOLD,3)
    text(d,(98,372),pg['left']['body'],DENG(14),BODY,ls=1.35,max_w=508)
    card(d,[673,288,1263,600],fill=NAVY,edge=NAVY)
    text(d,(701,314),pg['right']['head'],YHB(17),WHITE); line(d,(701,350),(753,350),TEALBR,3)
    text(d,(701,372),pg['right']['body'],DENG(14),NAVYTX,ls=1.35,max_w=508)
    text(d,(666,628),pg['caption'],DENG(13),TEAL,align='c')
    footer(d,no,total,meta)

def render_cardsRow(d,pg,no,total,meta):
    header(d,pg['sec'],pg['title'])
    text(d,(666,168),pg['lead'],DENG(14),BODY,align='c')
    xs=[70,475,880]
    for bx,cd in zip(xs,pg['cards']):
        card(d,[bx,214,bx+383,498])
        text(d,(bx+24,250),cd['head'],YHB(18),INK)
        line(d,(bx+24,290),(bx+76,290),GOLD,3)
        text(d,(bx+24,312),cd['body'],DENG(14),BODY,ls=1.45,max_w=345)
    text(d,(666,560),pg['caption'],DENG(14),TEAL,align='c')
    footer(d,no,total,meta)

def render_peak(d,pg,no,total,meta):
    # 破格峰页:浅底(与深底收尾页区分)、无页眉页脚、全场最大字、大留白;punch 用深青条作视觉锚
    text(d,(666,190),pg['kicker'],YHB(15),TEAL,align='c')
    line(d,(631,232),(701,232),GOLD,3)
    text(d,(666,290),pg['big'][0],YHB(52),INK,align='c')
    text(d,(666,372),pg['big'][1],YHB(52),TEAL,align='c')
    rrect(d,[383,470,949,532],fill=NAVY,r=14)
    text(d,(666,487),pg['punch'],YHB(23),WHITE,align='c')
    text(d,(666,556),pg['sub'],DENG(14),MUTE,align='c')

def render_compareText(d,pg,no,total,meta):
    header(d,pg['sec'],pg['title'])
    card(d,[70,176,660,562])
    text(d,(98,204),pg['left']['head'],YHB(17),INK); line(d,(98,240),(150,240),GOLD,3)
    text(d,(98,264),pg['left']['body'],DENG(14),BODY,ls=1.5,max_w=508)
    text(d,(98,470),pg['left']['tail'],DENG(14),TEAL,ls=1.45,max_w=508)
    card(d,[673,176,1263,562],fill=NAVY,edge=NAVY)
    text(d,(701,204),pg['right']['head'],YHB(17),WHITE); line(d,(701,240),(753,240),TEALBR,3)
    text(d,(701,264),pg['right']['body'],DENG(14),NAVYTX,ls=1.5,max_w=508)
    text(d,(701,490),pg['right']['tail'],DENG(14),TEALBR,ls=1.45,max_w=508)
    rrect(d,[70,582,1263,648],fill=ICON_T,r=12)
    text(d,(666,600),pg['banner'],YHB(18),TEAL,align='c')
    footer(d,no,total,meta)

def render_cardsCol(d,pg,no,total,meta):
    header(d,pg['sec'],pg['title'])
    tops=[172,304,436]
    for i,(top,cd) in enumerate(zip(tops,pg['cards']),1):
        infocard(d,top,i,cd['head'],cd['body'])
    banner(d,pg['banner'],pg.get('bannerStyle','navy'))
    footer(d,no,total,meta)

def render_compareList(d,pg,no,total,meta):
    header(d,pg['sec'],pg['title'])
    card(d,[70,176,660,600])
    text(d,(98,202),pg['left']['head'],YHB(18),INK); line(d,(98,240),(150,240),GOLD,3)
    yy=266
    for it in pg['left']['items']:
        circle(d,108,yy+9,4,fill=GOLD); yy=text(d,(124,yy),it,DENG(14),BODY,ls=1.3,max_w=505)+16
    rrect(d,[96,402,634,496],fill=ICON_G,r=10)
    text(d,(116,420),pg['left']['inset'],DENG(13.5),REDINK,ls=1.5)
    card(d,[673,176,1263,600],fill=NAVY,edge=NAVY)
    text(d,(701,202),pg['right']['head'],YHB(18),WHITE); line(d,(701,240),(753,240),TEALBR,3)
    yy=266
    for it in pg['right']['items']:
        circle(d,711,yy+9,4,fill=TEALBR); yy=text(d,(727,yy),it,DENG(14),NAVYTX,ls=1.3,max_w=505)+16
    text(d,(701,476),pg['right']['tail'],DENG(14),TEALBR,ls=1.4,max_w=505)
    text(d,(666,624),pg['caption'],DENG(13),TEAL,align='c')
    footer(d,no,total,meta)

def render_panels(d,pg,no,total,meta):
    header(d,pg['sec'],pg['title'])
    boxes=[(176,388,200,236,258,344),(404,600,428,464,486,556)]
    for (t,b,hy,ly,by,gy),pn in zip(boxes,pg['panels']):
        card(d,[70,t,1263,b])
        text(d,(98,hy),pn['head'],YHB(17),INK); line(d,(98,ly),(150,ly),GOLD,3)
        text(d,(98,by),pn['body'],DENG(14),BODY,ls=1.45,max_w=1130)
        text(d,(98,gy),pn['highlight'],YHB(15),TEAL)
    footer(d,no,total,meta)

def render_dualCost(d,pg,no,total,meta):
    header(d,pg['sec'],pg['title'])
    for bx,col in zip([70,673],pg['cols']):
        card(d,[bx,176,bx+590,600])
        text(d,(bx+28,200),col['tag'],YHB(12),GOLD)
        text(d,(bx+28,222),col['head'],YHB(18),INK); line(d,(bx+28,262),(bx+80,262),GOLD,3)
        text(d,(bx+28,288),'短期表现',YHB(14),BODY)
        text(d,(bx+28,316),col['short'],DENG(14),BODY,ls=1.4,max_w=505)
        text(d,(bx+28,360),'中长期反噬',YHB(14),REDINK)
        text(d,(bx+28,388),col['long'],DENG(14),BODY,ls=1.4,max_w=505)
        text(d,(bx+28,492),'现实案例',YHB(12),GOLD)
        text(d,(bx+28,516),col['case'],DENG(14),BODY,ls=1.4,max_w=505)
    text(d,(666,628),pg['caption'],YHB(14),INK,align='c')
    footer(d,no,total,meta)

def render_closing(d,pg,no,total,meta):
    for bx,by,s,c in [(1148,120,44,TEALBR),(1212,214,26,GOLD),(1120,252,16,TEALBR)]:
        rrect(d,[bx,by,bx+s,by+s],fill=c,r=6)
    text(d,(74,138),pg['kicker'],YHB(14),TEALBR)
    text(d,(70,206),pg['big1'],YHB(42),WHITE)
    text(d,(70,282),pg['big2'],YHB(42),TEALBR)
    line(d,(74,384),(360,384),GOLD,4)
    text(d,(74,412),pg['body'],DENG(18),NAVYTX,ls=1.5,max_w=1150)
    text(d,(74,540),pg['punch'],YHB(20),WHITE)
    line(d,(70,694),(1263,694),DIM,1)
    text(d,(70,706),pg['footerLeft'],DENG(13),MUTE)
    text(d,(1263,706),pg['footerRight'],DENG(13),MUTE,align='r')

RENDER={'cover':render_cover,'statement':render_statement,'cardsRow':render_cardsRow,
        'peak':render_peak,'compareText':render_compareText,'cardsCol':render_cardsCol,
        'compareList':render_compareList,'panels':render_panels,'dualCost':render_dualCost,
        'closing':render_closing}

def main():
    data=json.load(open(DATA,encoding='utf-8'))
    pages=data['pages']; total=len(pages); meta=data['meta']
    os.makedirs(OUTDIR,exist_ok=True)
    for i,pg in enumerate(pages,1):
        bg = NAVY if pg['type']=='closing' else BG
        img=Image.new('RGB',(int(W*SC),int(H*SC)),bg); d=ImageDraw.Draw(img)
        RENDER[pg['type']](d,pg,i,total,meta)
        img.save(os.path.join(OUTDIR,f'p{i:02d}.png'))
    print('saved',total,'pages ->',OUTDIR)

main()
