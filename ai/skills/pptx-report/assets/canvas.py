# -*- coding: utf-8 -*-
"""汇报 PPT 绘图层：一份页面代码，同时画到两个后端，坐标 1:1。
- PilCanvas：Pillow 预览图，逐页 Read 自检（本机没有 PowerPoint / LibreOffice 时唯一的可视自检手段）
- PptxCanvas：python-pptx 成品，形状全部原生可编辑

坐标：画布 1333x750 逻辑像素 = 13.333x7.5 英寸（16:9 宽屏），1 逻辑像素 = 0.01 英寸。
字号：一律用 pt（与 PowerPoint 一致）。预览按 pt→像素换算，保证预览与成品的字相对版面一样大。
字号下限（官方 pptx 技能的排版标准）：页标题 ≥ 32pt，正文 ≥ 14pt，注释 ≥ 10pt。低于 MIN_PT 直接报错，
防止「预览看着清楚、投影出来太小」——2026-10-14 实际踩过：按像素写字号，正文只有 9pt。

页面函数签名：fn(c, no, total)，c 是任一后端的画布；用法见 example_deck.py。
"""
import math
import os
import sys

W, H = 1333, 750
MIN_PT = 10            # 任何文字不得小于 10pt
FONT = '微软雅黑'
PT2PX = 100 / 72       # 1pt = 1/72 英寸 = 1.389 逻辑像素

# ---------- 默认配色（雅版商务，可按主题整体替换） ----------
BG = 'EEF1F6'; CARD = 'FFFFFF'; EDGE = 'E0E5EE'; SHADOW = 'D6DBE6'
INK = '17243F'; BODY = '4F5F7A'; MUTE = '8A9BB8'; NAVY = '0E1A33'
TEAL = '0E8D80'; TEALBR = '37D3C7'; GOLD = 'C98A2E'; ICON_T = 'E8F6F3'; ICON_G = 'FBEFD9'
NAVYTX = 'D2E2F4'; WHITE = 'FFFFFF'; DIM = '2E3E62'


def rgb(h):
    return int(h[0:2], 16), int(h[2:4], 16), int(h[4:6], 16)


def _check(size, s):
    if size < MIN_PT:
        raise ValueError(f'字号 {size}pt 小于下限 {MIN_PT}pt：{s[:20]!r}——删字、放大容器或拆页，不要缩字')


# =====================================================================
class PilCanvas:
    SC = 1.2   # 预览缩放：单页约 1600px 宽，够看清中文、查溢出

    def __init__(self, bg=BG):
        from PIL import Image, ImageDraw
        self.img = Image.new('RGB', (int(W * self.SC), int(H * self.SC)), rgb(bg))
        self.d = ImageDraw.Draw(self.img)

    def X(self, v):
        return int(v * self.SC)

    def font(self, pt, bold):
        from PIL import ImageFont
        name = 'msyhbd.ttc' if bold else 'msyh.ttc'
        return ImageFont.truetype(rf'C:\Windows\Fonts\{name}', int(pt * PT2PX * self.SC))

    def rect(self, x, y, w, h, fill=None, line=None, lw=1.0, r=0, dash=False, shadow=False):
        X = self.X
        if shadow:
            self.d.rounded_rectangle([X(x + 4), X(y + 5), X(x + w + 4), X(y + h + 5)], radius=X(r), fill=rgb(SHADOW))
        if fill:
            self.d.rounded_rectangle([X(x), X(y), X(x + w), X(y + h)], radius=X(r), fill=rgb(fill))
        if line:
            if dash:
                for a, b in [((x, y), (x + w, y)), ((x + w, y), (x + w, y + h)), ((x + w, y + h), (x, y + h)), ((x, y + h), (x, y))]:
                    self._dash(a, b, line, lw)
            else:
                self.d.rounded_rectangle([X(x), X(y), X(x + w), X(y + h)], radius=X(r), outline=rgb(line), width=max(1, X(lw)))

    def _dash(self, a, b, color, lw, seg=8, gap=6):
        (x1, y1), (x2, y2) = a, b
        L = math.hypot(x2 - x1, y2 - y1)
        if not L:
            return
        ux, uy = (x2 - x1) / L, (y2 - y1) / L
        t = 0
        while t < L:
            e = min(t + seg, L)
            self.d.line([self.X(x1 + ux * t), self.X(y1 + uy * t), self.X(x1 + ux * e), self.X(y1 + uy * e)], fill=rgb(color), width=max(1, self.X(lw)))
            t += seg + gap

    def circle(self, cx, cy, r, fill):
        X = self.X
        self.d.ellipse([X(cx - r), X(cy - r), X(cx + r), X(cy + r)], fill=rgb(fill))

    def line(self, x1, y1, x2, y2, color, lw=1.5, dash=False, arrow=None):
        if dash:
            self._dash((x1, y1), (x2, y2), color, lw)
        else:
            self.d.line([self.X(x1), self.X(y1), self.X(x2), self.X(y2)], fill=rgb(color), width=max(1, self.X(lw)))
        heads = {'end': [(x2, y2, x1, y1)], 'both': [(x2, y2, x1, y1), (x1, y1, x2, y2)]}.get(arrow, [])
        for tx, ty, fx, fy in heads:
            ang = math.atan2(ty - fy, tx - fx)
            s = 9 + lw * 1.5
            pts = [(tx, ty), (tx - s * math.cos(ang - 0.45), ty - s * math.sin(ang - 0.45)), (tx - s * math.cos(ang + 0.45), ty - s * math.sin(ang + 0.45))]
            self.d.polygon([(self.X(px), self.X(py)) for px, py in pts], fill=rgb(color))

    def _wrap(self, s, font, w):
        """按 PowerPoint 的习惯折行：中文逐字可断，连续的英文字母、数字、小数点作为一个整体不拆开。"""
        import re
        lines = []
        for para in s.split('\n'):
            cur = ''
            for tok in re.findall(r'[A-Za-z0-9.\-]+|.', para):
                if not cur or self.d.textlength(cur + tok, font=font) <= self.X(w):
                    cur += tok
                else:
                    lines.append(cur.rstrip())
                    cur = tok.lstrip()
            lines.append(cur)
        return lines

    @staticmethod
    def _autospace(s):
        """模拟 PowerPoint / LibreOffice 在中文与西文、数字之间自动加的间距（约 1/4 字宽）。
        不模拟的话，预览比实际窄，真实渲染里会多折一行（2026-10-14 实测：标签末字被挤到第二行）。"""
        import re
        s = re.sub(r'([一-鿿　-〿＀-￯])([A-Za-z0-9])', r'\1 \2', s)
        return re.sub(r'([A-Za-z0-9])([一-鿿　-〿＀-￯])', r'\1 \2', s)

    def text(self, x, y, w, h, s, size, color, bold=False, align='l', valign='t', ls=1.2):
        _check(size, s)
        font = self.font(size, bold)
        lines = self._wrap(self._autospace(s), font, w)
        asc, desc = font.getmetrics()
        lh = (asc + desc) * ls
        total = lh * len(lines)
        if total > self.X(h) * 1.2 + self.X(4):   # 单行文字比容器略高属正常，只报明显超出（多半是折了行）
            print(f'  [溢出] {s[:16]!r} 需要 {total / self.SC:.0f}px 高，容器只有 {h}px')
        py = self.X(y)
        if valign == 'm':
            py = self.X(y) + (self.X(h) - total) / 2
        elif valign == 'b':
            py = self.X(y + h) - total
        for ln in lines:
            tw = self.d.textlength(ln, font=font)
            ox = self.X(x) if align == 'l' else self.X(x + w) - tw if align == 'r' else self.X(x) + (self.X(w) - tw) / 2
            self.d.text((ox, py), ln, font=font, fill=rgb(color))
            py += lh

    def notes(self, s):
        pass

    def save(self, path):
        self.img.save(path)


# =====================================================================
class PptxCanvas:
    def __init__(self, prs, bg=BG):
        from pptx.dml.color import RGBColor
        self.RGB = lambda h: RGBColor(*rgb(h))
        self.s = prs.slides.add_slide(prs.slide_layouts[6])
        f = self.s.background.fill
        f.solid()
        f.fore_color.rgb = self.RGB(bg)

    @staticmethod
    def I(v):
        from pptx.util import Emu
        return Emu(int(v / 100 * 914400))

    @staticmethod
    def _plain(sp):
        """去掉形状的主题样式引用（p:style）。否则 LibreOffice 会按主题给每个形状加阴影、描边，
        与 PowerPoint 显示不一致；填充、线条都由本文件显式设置，不依赖样式。"""
        from pptx.oxml.ns import qn
        st = sp._element.find(qn('p:style'))
        if st is not None:
            sp._element.remove(st)

    def _shadow(self, sp):
        from pptx.oxml.ns import qn
        spPr = sp._element.spPr
        for old in spPr.findall(qn('a:effectLst')):   # shadow.inherit=False 已放了一个空的，先去掉
            spPr.remove(old)
        eff = spPr.makeelement(qn('a:effectLst'), {})
        sh = eff.makeelement(qn('a:outerShdw'), {'blurRad': '45720', 'dist': '22860', 'dir': '5400000', 'rotWithShape': '0'})
        cl = sh.makeelement(qn('a:srgbClr'), {'val': '8893A8'})
        cl.append(cl.makeelement(qn('a:alpha'), {'val': '36000'}))
        sh.append(cl)
        eff.append(sh)
        spPr.append(eff)

    def rect(self, x, y, w, h, fill=None, line=None, lw=1.0, r=0, dash=False, shadow=False):
        from pptx.enum.shapes import MSO_SHAPE
        from pptx.enum.dml import MSO_LINE
        from pptx.util import Pt
        sp = self.s.shapes.add_shape(MSO_SHAPE.ROUNDED_RECTANGLE if r else MSO_SHAPE.RECTANGLE, self.I(x), self.I(y), self.I(w), self.I(h))
        if r:
            sp.adjustments[0] = min(0.5, r / min(w, h))
        if fill:
            sp.fill.solid()
            sp.fill.fore_color.rgb = self.RGB(fill)
        else:
            sp.fill.background()
        if line:
            sp.line.color.rgb = self.RGB(line)
            sp.line.width = Pt(lw * 0.72)
            if dash:
                sp.line.dash_style = MSO_LINE.DASH
        else:
            sp.line.fill.background()
        sp.shadow.inherit = False      # 关掉继承阴影，只给显式要求的卡片加
        self._plain(sp)
        if shadow:
            self._shadow(sp)
        return sp

    def circle(self, cx, cy, r, fill):
        from pptx.enum.shapes import MSO_SHAPE
        sp = self.s.shapes.add_shape(MSO_SHAPE.OVAL, self.I(cx - r), self.I(cy - r), self.I(2 * r), self.I(2 * r))
        sp.fill.solid()
        sp.fill.fore_color.rgb = self.RGB(fill)
        sp.line.fill.background()
        sp.shadow.inherit = False
        self._plain(sp)

    def line(self, x1, y1, x2, y2, color, lw=1.5, dash=False, arrow=None):
        from pptx.enum.shapes import MSO_CONNECTOR
        from pptx.enum.dml import MSO_LINE
        from pptx.oxml.ns import qn
        from pptx.util import Pt
        c = self.s.shapes.add_connector(MSO_CONNECTOR.STRAIGHT, self.I(x1), self.I(y1), self.I(x2), self.I(y2))
        self._plain(c)
        c.line.color.rgb = self.RGB(color)
        c.line.width = Pt(lw * 0.72)
        if dash:
            c.line.dash_style = MSO_LINE.DASH
        ln = c.line._get_or_add_ln()
        if arrow in ('end', 'both'):
            ln.append(ln.makeelement(qn('a:tailEnd'), {'type': 'triangle', 'w': 'med', 'len': 'med'}))
        if arrow == 'both':
            ln.append(ln.makeelement(qn('a:headEnd'), {'type': 'triangle', 'w': 'med', 'len': 'med'}))

    def text(self, x, y, w, h, s, size, color, bold=False, align='l', valign='t', ls=1.2):
        from pptx.enum.text import PP_ALIGN, MSO_ANCHOR
        from pptx.oxml.ns import qn
        from pptx.util import Pt
        _check(size, s)
        tb = self.s.shapes.add_textbox(self.I(x), self.I(y), self.I(w), self.I(h))
        tf = tb.text_frame
        tf.word_wrap = True
        tf.margin_left = tf.margin_right = tf.margin_top = tf.margin_bottom = 0
        tf.vertical_anchor = {'t': MSO_ANCHOR.TOP, 'm': MSO_ANCHOR.MIDDLE, 'b': MSO_ANCHOR.BOTTOM}[valign]
        for i, para in enumerate(s.split('\n')):
            p = tf.paragraphs[0] if i == 0 else tf.add_paragraph()
            p.alignment = {'l': PP_ALIGN.LEFT, 'c': PP_ALIGN.CENTER, 'r': PP_ALIGN.RIGHT}[align]
            p.line_spacing = ls * 0.95
            p.space_before = Pt(0)
            p.space_after = Pt(0)
            run = p.add_run()
            run.text = para
            run.font.size = Pt(size)
            run.font.bold = bold
            run.font.color.rgb = self.RGB(color)
            run.font.name = FONT
            rPr = run._r.get_or_add_rPr()
            for tag in ('a:ea', 'a:cs'):          # 中文必须设东亚字体，否则中文不用微软雅黑
                rPr.append(rPr.makeelement(qn(tag), {'typeface': FONT}))

    def notes(self, s):
        self.s.notes_slide.notes_text_frame.text = s


# =====================================================================
# 常用部件（尺寸按「投影可读」设定）
# =====================================================================
def header(c, sec, title):
    """页眉：小节号 + 页标题。官方技能指出标题下加装饰短线是 AI 生成页面的典型痕迹，这里不加。"""
    c.text(70, 40, 800, 26, sec, 14, TEAL, bold=True)
    c.text(70, 66, 1193, 64, title, 32, INK, bold=True, valign='m')


def footer(c, no, total, label):
    c.text(70, 712, 800, 22, label, 10, MUTE)
    c.text(963, 712, 300, 22, f'{no} / {total}', 10, MUTE, align='r')


def card(c, x, y, w, h, fill=CARD, edge=EDGE, r=14):
    c.rect(x, y, w, h, fill=fill, line=edge, lw=1.4, r=r, shadow=True)


def chip(c, x, y, w, h, s, fill=ICON_T, color=TEAL, size=16, bold=True, line=None, dash=False):
    c.rect(x, y, w, h, fill=fill, line=line, lw=1.4, r=10, dash=dash)
    c.text(x + 6, y, w - 12, h, s, size, color, bold=bold, align='c', valign='m')


def numchip(c, cx, cy, idx, gold=False):
    c.circle(cx, cy, 26, ICON_G if gold else ICON_T)
    c.text(cx - 26, cy - 26, 52, 52, f'{idx:02d}', 18, GOLD if gold else TEAL, bold=True, align='c', valign='m')


# =====================================================================
def run(pages, notes=None, bg=BG):
    """命令行入口：python xxx.py preview [输出目录] | python xxx.py pptx <输出文件>
    pages 每项为 (key, fn) 或 (key, fn, 背景色)，深色收尾页传 NAVY。"""
    mode = sys.argv[1] if len(sys.argv) > 1 else 'preview'
    total = len(pages)
    notes = notes or {}
    if mode == 'preview':
        out = sys.argv[2] if len(sys.argv) > 2 else os.path.join(os.getcwd(), 'pages')
        os.makedirs(out, exist_ok=True)
        for i, pg in enumerate(pages, 1):
            key, fn = pg[0], pg[1]
            cv = PilCanvas(pg[2] if len(pg) > 2 else bg)
            print(f'p{i:02d} {key}')
            fn(cv, i, total)
            cv.save(os.path.join(out, f'p{i:02d}.png'))
        print('preview ->', out)
    else:
        from pptx import Presentation
        from pptx.util import Inches
        prs = Presentation()
        prs.slide_width, prs.slide_height = Inches(13.333), Inches(7.5)
        for i, pg in enumerate(pages, 1):
            key, fn = pg[0], pg[1]
            cv = PptxCanvas(prs, pg[2] if len(pg) > 2 else bg)
            fn(cv, i, total)
            cv.notes(notes.get(key, ''))
        prs.save(sys.argv[2])
        print('pptx ->', sys.argv[2])
