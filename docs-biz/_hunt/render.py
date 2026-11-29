import pymupdf
src=r"D:\home\work\data\xxx\nexGrain\docs-biz\_hunt\gf_tongchuan_guifan.pdf"
d=r"D:\home\work\data\xxx\nexGrain\docs-biz\_hunt"
doc=pymupdf.open(src)
print("pages:",doc.page_count)
# report per-page text length for first 12 and total
tot=0
lens=[]
for i,pg in enumerate(doc):
    t=pg.get_text().strip()
    lens.append(len(t))
    tot+=len(t)
print("total text chars:",tot)
print("first 15 page text lens:",lens[:15])
for i in range(min(6,doc.page_count)):
    pix=doc[i].get_pixmap(dpi=130)
    pix.save(rf"{d}\pg_{i+1:03d}.png")
    print("saved pg",i+1,pix.width,pix.height)
