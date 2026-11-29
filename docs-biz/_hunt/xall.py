import pymupdf, os
src=r"D:\home\work\data\xxx\nexGrain\docs-biz\_hunt\gf_tongchuan_guifan.pdf"
outdir=r"D:\home\work\data\xxx\nexGrain\docs-biz\_hunt\pages"
os.makedirs(outdir,exist_ok=True)
doc=pymupdf.open(src)
n=0
for i in range(doc.page_count):
    pg=doc[i]
    imgs=pg.get_images(full=True)
    if not imgs: continue
    xref=imgs[0][0]
    info=doc.extract_image(xref)
    fn=os.path.join(outdir,f"p{i+1:03d}.{info['ext']}")
    open(fn,"wb").write(info["image"])
    n+=1
print("extracted",n,"pages ->",outdir)
