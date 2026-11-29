import pymupdf
src=r"D:\home\work\data\xxx\nexGrain\docs-biz\_hunt\gf_tongchuan_guifan.pdf"
doc=pymupdf.open(src)
for i in range(doc.page_count):
    pg=doc[i]
    imgs=pg.get_images(full=True)
    dr=pg.get_drawings()
    if imgs or len(dr)>0 or len(pg.get_text().strip())>0:
        print(i+1, "imgs=",len(imgs), "drawings=",len(dr), "textlen=",len(pg.get_text().strip()))
    if i>40: break
print("---- sample page 1 meta ----")
p0=doc[0]
print(p0.rect, p0.rotation)
print(p0.get_text("text")[:200])
