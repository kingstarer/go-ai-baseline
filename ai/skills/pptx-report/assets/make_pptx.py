# -*- coding: utf-8 -*-
"""雅版汇报 PPTX —— JSON 驱动的 python-pptx 落地渲染器(读 content.json,与 preview.py 1:1)。
坐标:像素/100 = 英寸。每页备注写入 pg['notes']。peak=破格峰页。"""
import json, os
from pptx import Presentation
from pptx.util import Inches, Pt
from pptx.dml.color import RGBColor
from pptx.enum.text import PP_ALIGN, MSO_ANCHOR
from pptx.enum.shapes import MSO_SHAPE
from pptx.oxml.ns import qn

HERE = os.path.dirname(os.path.abspath(__file__))
DATA = os.path.join(HERE, 'content.json')
OUT  = os.path.join(HERE, 'deck.pptx')   # 自检在 scratchpad 生成;成品改存 docs\<主题>_PPT\ 子目录

def c(h): return RGBColor(int(h[0:2],16),int(h[2:4],16),int(h[4:6],16))
BG=c('EEF1F6'); CARD=c('FFFFFF'); EDGE=c('E0E5EE'); INK=c('17243F'); BODY=c('5C6C87')
MUTE=c('94A6C4'); NAVY=c('0E1A33'); TEAL=c('0E8D80'); TEALBR=c('37D3C7')
GOLD=c('D39A3C'); ICON_T=c('E8F6F3'); ICON_G=c('FBEFD9'); NAVYTX=c('D2E2F4')
WHITE=c('FFFFFF'); REDINK=c('AA4834'); DIM=c('2E3E62')
FONT='微软雅黑'

prs=Presentation(); prs.slide_width=Inches(13.333); prs.slide_height=Inches(7.5)
BLANK=prs.slide_layouts[6]

def set_ea(run,name):
    run.font.name=name; rPr=run._r.get_or_add_rPr()
    for tag in ('a:ea','a:cs'):
        el=rPr.find(qn(tag))
        if el is None: el=rPr.makeelement(qn(tag),{}); rPr.append(el)
        el.set('typeface',name)

def add_shadow(sp,blur='45720',dist='22860',alpha='36000',col='8893A8'):
    spPr=sp._element.spPr
    for e in spPr.findall(qn('a:effectLst')): spPr.remove(e)
    eff=spPr.makeelement(qn('a:effectLst'),{})
    sh=eff.makeelement(qn('a:outerShdw'),{'blurRad':blur,'dist':dist,'dir':'5400000','rotWithShape':'0'})
    cl=sh.makeelement(qn('a:srgbClr'),{'val':col}); a=cl.makeelement(qn('a:alpha'),{'val':alpha})
    cl.append(a); sh.append(cl); eff.append(sh); spPr.append(eff)

def slide(bg=BG):
    s=prs.slides.add_slide(BLANK); f=s.background.fill; f.solid(); f.fore_color.rgb=bg; return s

def box(s,l,t,w,h,anchor=MSO_ANCHOR.TOP):
    tb=s.shapes.add_textbox(Inches(l),Inches(t),Inches(w),Inches(h)); tf=tb.text_frame
    tf.word_wrap=True; tf.vertical_anchor=anchor
    tf.margin_left=0; tf.margin_right=0; tf.margin_top=0; tf.margin_bottom=0; return tf

def para(tf,text,size,color,bold=False,first=False,sa=4,ls=1.22,align=PP_ALIGN.LEFT):
    p=tf.paragraphs[0] if first else tf.add_paragraph()
    p.alignment=align; p.space_before=Pt(0); p.space_after=Pt(sa); p.line_spacing=ls
    r=p.add_run(); r.text=text; r.font.size=Pt(size); r.font.bold=bold; r.font.color.rgb=color
    set_ea(r,FONT); return p

def shape(s,kind,l,t,w,h,fill,line=None,lw=1.0,adj=None,shadow=False):
    sp=s.shapes.add_shape(kind,Inches(l),Inches(t),Inches(w),Inches(h))
    sp.fill.solid(); sp.fill.fore_color.rgb=fill
    if line is None: sp.line.fill.background()
    else: sp.line.color.rgb=line; sp.line.width=Pt(lw)
    sp.shadow.inherit=False
    if adj is not None:
        try: sp.adjustments[0]=adj
        except Exception: pass
    if shadow: add_shadow(sp)
    return sp

def hline(s,l,t,w,color,h=0.035):
    shape(s,MSO_SHAPE.RECTANGLE,l,t,w,h,color)

def card(s,l,t,w,h,fill=CARD,line=EDGE,shadow=True):
    shape(s,MSO_SHAPE.ROUNDED_RECTANGLE,l,t,w,h,fill,line=line,lw=1.2,adj=0.045,shadow=shadow)

def dot(s,cx,cy,color,r=0.04):
    shape(s,MSO_SHAPE.OVAL,cx-r,cy-r,2*r,2*r,color)

def ctext(s,t,text,size,color,bold=False,ls=1.15,h=0.6,anchor=MSO_ANCHOR.TOP):
    para(box(s,0.70,t,11.93,h,anchor),text,size,color,bold=bold,first=True,sa=0,ls=ls,align=PP_ALIGN.CENTER)

def header(s,sec,title):
    para(box(s,0.72,0.50,11,0.4),sec,12.5,TEAL,bold=True,first=True)
    para(box(s,0.70,0.78,11.5,0.6),title,24,INK,bold=True,first=True)
    hline(s,0.72,1.30,0.60,GOLD,0.045)

def footer(s,no,total,meta):
    hline(s,0.70,7.00,11.93,EDGE,0.012)
    para(box(s,0.70,7.08,7,0.3),meta['footer'],10,MUTE,first=True)
    para(box(s,5.0,7.08,7.33,0.3),f'{no:02d} / {total:02d}',10,MUTE,first=True,align=PP_ALIGN.RIGHT)

def numchip(s,cx,cy,idx,gold=False):
    bg=ICON_G if gold else ICON_T; col=GOLD if gold else TEAL
    shape(s,MSO_SHAPE.OVAL,cx-0.30,cy-0.30,0.60,0.60,bg)
    para(box(s,cx-0.30,cy-0.30,0.60,0.60,anchor=MSO_ANCHOR.MIDDLE),f'{idx:02d}',16,col,bold=True,first=True,sa=0,align=PP_ALIGN.CENTER)

def infocard(s,top,idx,lead,desc):
    card(s,0.70,top,11.93,1.20)
    numchip(s,1.38,top+0.60,idx,gold=(idx%2==0))
    tf=box(s,1.96,top+0.16,10.3,0.95)
    para(tf,lead,15,INK,bold=True,first=True,sa=4,ls=1.0)
    para(tf,desc,12,BODY,sa=0,ls=1.28)

def banner(s,txt,style):
    if style=='teal':
        shape(s,MSO_SHAPE.ROUNDED_RECTANGLE,0.70,5.84,11.93,0.64,ICON_T,adj=0.18)
        para(box(s,0.70,5.84,11.93,0.64,anchor=MSO_ANCHOR.MIDDLE),txt,12,TEAL,bold=True,first=True,sa=0,align=PP_ALIGN.CENTER)
    else:
        shape(s,MSO_SHAPE.ROUNDED_RECTANGLE,0.70,5.84,11.93,0.64,NAVY,adj=0.18,shadow=True)
        para(box(s,0.70,5.84,11.93,0.64,anchor=MSO_ANCHOR.MIDDLE),txt,12.5,TEALBR,bold=True,first=True,sa=0,align=PP_ALIGN.CENTER)

# ===== 页型 =====
def render_cover(s,pg,no,total,meta):
    shape(s,MSO_SHAPE.ROUNDED_RECTANGLE,9.78,1.50,3.22,3.20,NAVY,adj=0.06,shadow=True)
    for bx,by,sz,col in [(11.80,1.20,0.46,TEALBR),(12.45,2.50,0.30,GOLD),(10.10,4.30,0.30,TEALBR),(9.40,2.10,0.22,GOLD)]:
        shape(s,MSO_SHAPE.ROUNDED_RECTANGLE,bx,by,sz,sz,col,adj=0.2)
    para(box(s,0.72,1.88,9,0.4),pg['kicker'],13.5,TEAL,bold=True,first=True)
    para(box(s,0.70,2.38,9.4,1.0),pg['title'],38,INK,bold=True,first=True,ls=1.0)
    para(box(s,0.74,3.38,9,0.5),pg['subtitle'],18,BODY,first=True)
    hline(s,0.74,4.02,2.86,GOLD,0.045)
    para(box(s,0.74,4.24,11,0.4),pg['tagline'],13,MUTE,first=True)
    shape(s,MSO_SHAPE.ROUNDED_RECTANGLE,0.70,5.40,8.10,0.60,ICON_G,adj=0.12)
    para(box(s,0.92,5.40,7.7,0.60,anchor=MSO_ANCHOR.MIDDLE),pg['note'],11,GOLD,first=True,sa=0)
    hline(s,0.70,6.94,11.93,EDGE,0.012)
    para(box(s,0.70,7.04,7,0.3),meta['author'],11,MUTE,first=True)
    para(box(s,5.0,7.04,7.33,0.3),meta['date'],11,MUTE,first=True,align=PP_ALIGN.RIGHT)

def render_statement(s,pg,no,total,meta):
    header(s,pg['sec'],pg['title'])
    card(s,0.70,1.76,11.93,0.90)
    ctext(s,2.02,pg['claim'],17,INK,bold=True,h=0.5)
    card(s,0.70,2.88,5.90,3.12)
    para(box(s,0.98,3.14,5.3,0.4),pg['left']['head'],14,INK,bold=True,first=True); hline(s,0.98,3.50,0.52,GOLD,0.035)
    para(box(s,0.98,3.72,5.08,2.0),pg['left']['body'],12,BODY,first=True,ls=1.45)
    card(s,6.73,2.88,5.90,3.12,fill=NAVY,line=NAVY)
    para(box(s,7.01,3.14,5.3,0.4),pg['right']['head'],14,WHITE,bold=True,first=True); hline(s,7.01,3.50,0.52,TEALBR,0.035)
    para(box(s,7.01,3.72,5.08,2.0),pg['right']['body'],12,NAVYTX,first=True,ls=1.45)
    ctext(s,6.28,pg['caption'],11,TEAL,h=0.3)
    footer(s,no,total,meta)

def render_cardsRow(s,pg,no,total,meta):
    header(s,pg['sec'],pg['title'])
    ctext(s,1.68,pg['lead'],12,BODY,h=0.3)
    for bx,cd in zip([0.70,4.75,8.80],pg['cards']):
        card(s,bx,2.14,3.83,2.84)
        para(box(s,bx+0.24,2.50,3.4,0.4),cd['head'],15,INK,bold=True,first=True)
        hline(s,bx+0.24,2.92,0.52,GOLD,0.035)
        para(box(s,bx+0.24,3.12,3.45,1.6),cd['body'],12,BODY,first=True,ls=1.45)
    ctext(s,5.60,pg['caption'],12,TEAL,h=0.3)
    footer(s,no,total,meta)

def render_peak(s,pg,no,total,meta):
    ctext(s,1.90,pg['kicker'],12.5,TEAL,bold=True,h=0.35)
    hline(s,6.31,2.32,0.70,GOLD,0.04)
    ctext(s,2.82,pg['big'][0],42,INK,bold=True,h=0.9,ls=1.0)
    ctext(s,3.64,pg['big'][1],42,TEAL,bold=True,h=0.9,ls=1.0)
    shape(s,MSO_SHAPE.ROUNDED_RECTANGLE,3.83,4.70,5.66,0.62,NAVY,adj=0.18,shadow=True)
    para(box(s,3.83,4.70,5.66,0.62,anchor=MSO_ANCHOR.MIDDLE),pg['punch'],19,WHITE,bold=True,first=True,sa=0,align=PP_ALIGN.CENTER)
    ctext(s,5.56,pg['sub'],12,MUTE,h=0.3)

def render_compareText(s,pg,no,total,meta):
    header(s,pg['sec'],pg['title'])
    card(s,0.70,1.76,5.90,3.86)
    para(box(s,0.98,2.04,5.3,0.4),pg['left']['head'],14,INK,bold=True,first=True); hline(s,0.98,2.40,0.52,GOLD,0.035)
    para(box(s,0.98,2.64,5.08,1.8),pg['left']['body'],12,BODY,first=True,ls=1.5)
    para(box(s,0.98,4.70,5.08,0.9),pg['left']['tail'],12,TEAL,first=True,ls=1.5)
    card(s,6.73,1.76,5.90,3.86,fill=NAVY,line=NAVY)
    para(box(s,7.01,2.04,5.3,0.4),pg['right']['head'],14,WHITE,bold=True,first=True); hline(s,7.01,2.40,0.52,TEALBR,0.035)
    para(box(s,7.01,2.64,5.08,1.8),pg['right']['body'],12,NAVYTX,first=True,ls=1.5)
    para(box(s,7.01,4.90,5.08,0.5),pg['right']['tail'],12,TEALBR,first=True,ls=1.5)
    shape(s,MSO_SHAPE.ROUNDED_RECTANGLE,0.70,5.82,11.93,0.66,ICON_T,adj=0.18)
    para(box(s,0.70,5.82,11.93,0.66,anchor=MSO_ANCHOR.MIDDLE),pg['banner'],18,TEAL,bold=True,first=True,sa=0,align=PP_ALIGN.CENTER)
    footer(s,no,total,meta)

def render_cardsCol(s,pg,no,total,meta):
    header(s,pg['sec'],pg['title'])
    for i,(top,cd) in enumerate(zip([1.72,3.04,4.36],pg['cards']),1):
        infocard(s,top,i,cd['head'],cd['body'])
    banner(s,pg['banner'],pg.get('bannerStyle','navy'))
    footer(s,no,total,meta)

def render_compareList(s,pg,no,total,meta):
    header(s,pg['sec'],pg['title'])
    card(s,0.70,1.76,5.90,4.24)
    para(box(s,0.98,2.02,5.3,0.4),pg['left']['head'],15,INK,bold=True,first=True); hline(s,0.98,2.40,0.52,GOLD,0.035)
    for i,it in enumerate(pg['left']['items']):
        ty=2.66+i*0.34; dot(s,1.08,ty+0.10,GOLD); para(box(s,1.24,ty,5.05,0.3),it,12,BODY,first=True,sa=0,ls=1.3)
    shape(s,MSO_SHAPE.ROUNDED_RECTANGLE,0.96,4.02,5.38,0.94,ICON_G,adj=0.10)
    tf=box(s,1.16,4.02,5.0,0.94,anchor=MSO_ANCHOR.MIDDLE)
    for j,ln in enumerate(pg['left']['inset'].split('\n')):
        para(tf,ln,11.5,REDINK,first=(j==0),sa=0,ls=1.45)
    card(s,6.73,1.76,5.90,4.24,fill=NAVY,line=NAVY)
    para(box(s,7.01,2.02,5.3,0.4),pg['right']['head'],15,WHITE,bold=True,first=True); hline(s,7.01,2.40,0.52,TEALBR,0.035)
    for i,it in enumerate(pg['right']['items']):
        ty=2.66+i*0.34; dot(s,7.11,ty+0.10,TEALBR); para(box(s,7.27,ty,5.05,0.3),it,12,NAVYTX,first=True,sa=0,ls=1.3)
    para(box(s,7.01,4.70,5.05,0.5),pg['right']['tail'],12,TEALBR,first=True,ls=1.4)
    ctext(s,6.24,pg['caption'],11,TEAL,h=0.3)
    footer(s,no,total,meta)

def render_panels(s,pg,no,total,meta):
    header(s,pg['sec'],pg['title'])
    geom=[(1.76,2.12,2.00,2.36,2.58,3.44),(4.04,1.96,4.28,4.64,4.86,5.56)]
    for (t,h,hy,ly,by,gy),pn in zip(geom,pg['panels']):
        card(s,0.70,t,11.93,h)
        para(box(s,0.98,hy,11.4,0.4),pn['head'],14,INK,bold=True,first=True); hline(s,0.98,ly,0.52,GOLD,0.035)
        para(box(s,0.98,by,11.3,0.9),pn['body'],12,BODY,first=True,ls=1.45)
        para(box(s,0.98,gy,11.3,0.4),pn['highlight'],12.5,TEAL,bold=True,first=True)
    footer(s,no,total,meta)

def render_dualCost(s,pg,no,total,meta):
    header(s,pg['sec'],pg['title'])
    for bx,col in zip([0.70,6.73],pg['cols']):
        card(s,bx,1.76,5.90,4.24)
        para(box(s,bx+0.28,2.00,5.3,0.3),col['tag'],10,GOLD,bold=True,first=True)
        para(box(s,bx+0.28,2.22,5.4,0.4),col['head'],15,INK,bold=True,first=True); hline(s,bx+0.28,2.62,0.52,GOLD,0.035)
        para(box(s,bx+0.28,2.86,5.3,0.3),'短期表现',12,BODY,bold=True,first=True)
        para(box(s,bx+0.28,3.14,5.05,0.4),col['short'],12,BODY,first=True,ls=1.4)
        para(box(s,bx+0.28,3.58,5.3,0.3),'中长期反噬',12,REDINK,bold=True,first=True)
        para(box(s,bx+0.28,3.86,5.05,0.9),col['long'],12,BODY,first=True,ls=1.4)
        para(box(s,bx+0.28,4.90,5.3,0.3),'现实案例',10,GOLD,bold=True,first=True)
        para(box(s,bx+0.28,5.14,5.05,0.5),col['case'],12,BODY,first=True,ls=1.4)
    ctext(s,6.26,pg['caption'],12,INK,bold=True,h=0.3)
    footer(s,no,total,meta)

def render_closing(s,pg,no,total,meta):
    for bx,by,sz,col in [(11.48,1.20,0.44,TEALBR),(12.12,2.14,0.26,GOLD),(11.20,2.52,0.16,TEALBR)]:
        shape(s,MSO_SHAPE.ROUNDED_RECTANGLE,bx,by,sz,sz,col,adj=0.2)
    para(box(s,0.74,1.38,9,0.4),pg['kicker'],12.5,TEALBR,bold=True,first=True)
    para(box(s,0.70,2.02,11.8,0.8),pg['big1'],33,WHITE,bold=True,first=True,ls=1.0)
    para(box(s,0.70,2.80,12.2,0.8),pg['big2'],33,TEALBR,bold=True,first=True,ls=1.0)
    hline(s,0.74,3.84,2.86,GOLD,0.04)
    para(box(s,0.74,4.12,11.5,1.1),pg['body'],14,NAVYTX,first=True,ls=1.5)
    para(box(s,0.74,5.40,11.8,0.4),pg['punch'],16,WHITE,bold=True,first=True)
    hline(s,0.70,6.94,11.93,DIM,0.012)
    para(box(s,0.70,7.04,7,0.3),pg['footerLeft'],12,MUTE,first=True)
    para(box(s,5.0,7.04,7.33,0.3),pg['footerRight'],12,MUTE,first=True,align=PP_ALIGN.RIGHT)

RENDER={'cover':render_cover,'statement':render_statement,'cardsRow':render_cardsRow,
        'peak':render_peak,'compareText':render_compareText,'cardsCol':render_cardsCol,
        'compareList':render_compareList,'panels':render_panels,'dualCost':render_dualCost,
        'closing':render_closing}

def main():
    data=json.load(open(DATA,encoding='utf-8'))
    pages=data['pages']; total=len(pages); meta=data['meta']
    os.makedirs(os.path.dirname(OUT),exist_ok=True)
    for i,pg in enumerate(pages,1):
        bg = NAVY if pg['type']=='closing' else BG
        s=slide(bg)
        RENDER[pg['type']](s,pg,i,total,meta)
        s.notes_slide.notes_text_frame.text=pg.get('notes','')
    prs.save(OUT); print('saved:',OUT)

main()
