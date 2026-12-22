# -*- coding: utf-8 -*-
"""风格二「得到」落地:读 keynote_layout.json。photo 页整铺烤好的底图;vector 页渐变+光晕;文字/形状按图元 1:1。
先跑 keynote_preview.py(生成 JSON + proc 底图),再跑本脚本。OUT 改成你的成品路径(成品存 docs/)。"""
import json, os
from pptx import Presentation
from pptx.util import Inches, Pt
from pptx.dml.color import RGBColor
from pptx.enum.text import PP_ALIGN, MSO_ANCHOR
from pptx.enum.shapes import MSO_SHAPE
from pptx.oxml.ns import qn
from pptx.oxml import parse_xml

DIR=os.path.dirname(os.path.abspath(__file__))
OUT=DIR+r'\keynote.pptx'   # 成品改存 docs\
LAY=json.load(open(DIR+r'\keynote_layout.json',encoding='utf-8'))
W=LAY['W']; H=LAY['H']; CORNERS=LAY['corners']; FONT='微软雅黑'
L=PP_ALIGN.LEFT; MID=MSO_ANCHOR.MIDDLE; RECT=MSO_SHAPE.RECTANGLE; RR=MSO_SHAPE.ROUNDED_RECTANGLE; OVAL=MSO_SHAPE.OVAL
A='xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"'
prs=Presentation(); prs.slide_width=Inches(W/100); prs.slide_height=Inches(H/100); BLANK=prs.slide_layouts[6]
def IN(px): return Inches(px/100.0)
def RGB(c): return RGBColor(c[0],c[1],c[2])
def hexs(c): return '%02X%02X%02X'%(c[0],c[1],c[2])
def set_ea(r):
    r.font.name=FONT; rPr=r._r.get_or_add_rPr()
    for t in ('a:ea','a:cs'):
        e=rPr.find(qn(t))
        if e is None: e=rPr.makeelement(qn(t),{}); rPr.append(e)
        e.set('typeface',FONT)
def clear_fill(spPr):
    for t in ('a:noFill','a:solidFill','a:gradFill','a:blipFill','a:pattFill','a:grpFill'):
        e=spPr.find(qn(t))
        if e is not None: spPr.remove(e)
def glow_fill(sp,c,alpha255):
    a=int(alpha255/255*100000); h=hexs(c); spPr=sp._element.spPr; clear_fill(spPr)
    el=parse_xml('<a:gradFill %s><a:gsLst>'
        '<a:gs pos="0"><a:srgbClr val="%s"><a:alpha val="%d"/></a:srgbClr></a:gs>'
        '<a:gs pos="100000"><a:srgbClr val="%s"><a:alpha val="0"/></a:srgbClr></a:gs>'
        '</a:gsLst><a:path path="circle"><a:fillToRect l="50000" t="50000" r="50000" b="50000"/></a:path></a:gradFill>'%(A,h,a,h))
    ln=spPr.find(qn('a:ln'))
    if ln is not None: ln.addprevious(el)
    else: spPr.append(el)
def text(s,x,y,size,txt,rgb,bold,alpha=None):
    boxh=size*1.6; cy=y+size*0.52; w=max(120,W-x+40)
    tb=s.shapes.add_textbox(IN(x),IN(cy-boxh/2),IN(w),IN(boxh)); tf=tb.text_frame
    tf.word_wrap=False; tf.vertical_anchor=MID
    tf.margin_left=0;tf.margin_right=0;tf.margin_top=0;tf.margin_bottom=0
    p=tf.paragraphs[0]; p.alignment=L; p.line_spacing=1.0
    r=p.add_run(); r.text=txt; r.font.size=Pt(round(size*0.72,1)); r.font.bold=bold; r.font.color.rgb=RGB(rgb); set_ea(r)
    if alpha is not None:
        rPr=r._r.get_or_add_rPr(); clr=rPr.find(qn('a:solidFill')).find(qn('a:srgbClr'))
        al=clr.makeelement(qn('a:alpha'),{}); al.set('val',str(int(alpha/255*100000))); clr.append(al)
def rect(s,b,rgb):
    sp=s.shapes.add_shape(RECT,IN(b[0]),IN(b[1]),IN(b[2]-b[0]),IN(b[3]-b[1])); sp.fill.solid(); sp.fill.fore_color.rgb=RGB(rgb); sp.line.fill.background(); sp.shadow.inherit=False
def rrect(s,b,rgb,r,outline,wpt):
    w=b[2]-b[0]; h=b[3]-b[1]; sp=s.shapes.add_shape(RR,IN(b[0]),IN(b[1]),IN(w),IN(h)); sp.shadow.inherit=False
    try: sp.adjustments[0]=max(0.0,min(0.5,r/min(w,h)))
    except Exception: pass
    if rgb: sp.fill.solid(); sp.fill.fore_color.rgb=RGB(rgb)
    else: sp.fill.background()
    if outline: sp.line.color.rgb=RGB(outline); sp.line.width=Pt(wpt)
    else: sp.line.fill.background()
def gradbg(s):
    sp=s.shapes.add_shape(RECT,0,0,IN(W),IN(H)); sp.line.fill.background(); sp.shadow.inherit=False
    sp.fill.gradient(); gs=sp.fill.gradient_stops; gs[0].position=0.0; gs[0].color.rgb=RGB(CORNERS[0]); gs[1].position=1.0; gs[1].color.rgb=RGB(CORNERS[3])
    try: sp.fill.gradient_angle=45.0
    except Exception: pass
for page in LAY['pages']:
    s=prs.slides.add_slide(BLANK); bg=page['bg']
    if bg['type']=='photo': s.shapes.add_picture(DIR+'\\'+bg['file'],0,0,width=IN(W),height=IN(H))
    else: gradbg(s)
    for op in page['ops']:
        k=op['op']
        if k=='glow':
            sp=s.shapes.add_shape(OVAL,IN(op['cx']-op['R']),IN(op['cy']-op['R']),IN(2*op['R']),IN(2*op['R'])); sp.shadow.inherit=False; sp.line.fill.background(); glow_fill(sp,op['rgb'],op['a'])
        elif k=='wm':   text(s,op['x'],op['y'],op['size'],op['s'],op['rgb'],True,alpha=op['a'])
        elif k=='text': text(s,op['x'],op['y'],op['size'],op['s'],op['rgb'],not op['reg'])
        elif k=='rect': rect(s,op['b'],op['rgb'])
        elif k=='rrect':rrect(s,op['b'],op['rgb'],op['r'],op['outline'],op['w'])
prs.save(OUT); print('saved:',OUT,len(LAY['pages']),'pages')
