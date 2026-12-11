# garam bot kit A, high quality.
# blender -b --python hq.py -- <outdir> [prefix] [resolution] [samples]
# Writes the app's layers to <outdir>/body and <outdir>/parts, and the
# renders they are made of to <outdir>.
import bpy,bmesh,sys,math,os
import numpy as np
from mathutils import Vector
argv=sys.argv[sys.argv.index("--")+1:]; OUT=argv[0]; ONLY=argv[1] if len(argv)>1 else None
RES=int(argv[2]) if len(argv)>2 else 1024; SAMP=int(argv[3]) if len(argv)>3 else 160
COL={"indigo":(0.32,0.40,0.95),"amber":(1.0,0.70,0.15),"teal":(0.15,0.85,0.72),"orange":(1.0,0.45,0.12),"rose":(1.0,0.35,0.52),"lime":(0.55,0.88,0.20)}
def lin(c): return tuple(((x+0.055)/1.055)**2.4 if x>0.04045 else x/12.92 for x in c)+(1,)
def reset():
    bpy.ops.wm.read_factory_settings(use_empty=True)
    pr=bpy.context.preferences.addons["cycles"].preferences; pr.compute_device_type="OPTIX"; pr.get_devices()
    for d in pr.devices: d.use=(d.type=="OPTIX")
    sc=bpy.context.scene; sc.render.engine="CYCLES"; sc.cycles.device="GPU"; sc.cycles.samples=SAMP; sc.cycles.use_denoising=True
    sc.render.resolution_x=sc.render.resolution_y=RES; sc.render.film_transparent=True; sc.view_settings.view_transform="AgX"; sc.view_settings.exposure=0.85
    try: sc.view_settings.look="AgX - Punchy"
    except Exception as e: print("LOOK",e)
    w=bpy.data.worlds.new("w"); sc.world=w; w.use_nodes=True; bg=w.node_tree.nodes["Background"]; bg.inputs[0].default_value=(0.78,0.80,0.85,1); bg.inputs[1].default_value=0.28
    cam=bpy.data.cameras.new("c"); cam.lens=125; co=bpy.data.objects.new("cam",cam); sc.collection.objects.link(co)
    co.location=(0,-11,1.75); co.rotation_euler=(Vector((0,0,1.05))-Vector(co.location)).to_track_quat("-Z","Y").to_euler(); sc.camera=co
    for n,loc,e,s in (("key",(-3.5,-5,5),520,3.5),("fill",(4.5,-4,1.8),150,4),("rim",(2,4.5,4.5),500,2.5),("top",(0,-1,6),120,4),("strip",(-1.5,-6,4.8),70,1.0)):
        l=bpy.data.lights.new(n,"AREA"); l.energy=e; l.size=s; o=bpy.data.objects.new(n,l); sc.collection.objects.link(o); o.location=loc
        o.rotation_euler=(Vector((0,0,1.1))-Vector(loc)).to_track_quat("-Z","Y").to_euler()
MATS={}
def mat(name,col=(1,1,1),rough=.4,emit=0,coat=0,metal=0,trans=0,sss=0,knit=False):
    k=(name,col)
    if k in MATS: return MATS[k]
    m=bpy.data.materials.new(name); m.use_nodes=True; nt=m.node_tree; b=nt.nodes["Principled BSDF"]
    b.inputs["Base Color"].default_value=lin(col); b.inputs["Roughness"].default_value=rough; b.inputs["Metallic"].default_value=metal
    if coat: b.inputs["Coat Weight"].default_value=coat; b.inputs["Coat Roughness"].default_value=.08
    if trans: b.inputs["Transmission Weight"].default_value=trans; b.inputs["IOR"].default_value=1.45
    if sss: b.inputs["Subsurface Weight"].default_value=sss; b.inputs["Subsurface Radius"].default_value=(.05,.05,.05)
    if emit: b.inputs["Emission Color"].default_value=lin(col); b.inputs["Emission Strength"].default_value=emit
    if knit:
        wv=nt.nodes.new("ShaderNodeTexWave"); wv.inputs["Scale"].default_value=18; wv.wave_type="BANDS"; wv.bands_direction="X"
        bp=nt.nodes.new("ShaderNodeBump"); bp.inputs["Strength"].default_value=.5
        nt.links.new(wv.outputs["Fac"],bp.inputs["Height"]); nt.links.new(bp.outputs["Normal"],b.inputs["Normal"])
    MATS[k]=m; return m
SHELL=lambda:mat("shell",(.93,.935,.945),.36,coat=.3,sss=.04)
GREY=lambda:mat("grey",(.36,.38,.42),.42,coat=.2)
INK=lambda:mat("ink",(.05,.055,.07),.32,coat=.4)
METAL=lambda:mat("metal",(.78,.8,.83),.22,metal=1)
GOLD=lambda:mat("gold",(.95,.76,.38),.2,metal=1)
def fin(o,m,smooth=True,sub=0):
    o.data.materials.append(m)
    if smooth:
        for p in o.data.polygons: p.use_smooth=True
    if sub: md=o.modifiers.new("s","SUBSURF"); md.levels=md.render_levels=sub
    return o
def cut(o,keep):
    bm=bmesh.new(); bm.from_mesh(o.data); bmesh.ops.delete(bm,geom=[v for v in bm.verts if not keep(v.co)],context="VERTS"); bm.to_mesh(o.data); bm.free()
def sphere(loc,sc,m,keep=None):
    bpy.ops.mesh.primitive_uv_sphere_add(segments=96,ring_count=48,location=loc); o=bpy.context.object; o.scale=sc
    if keep: cut(o,keep)
    return fin(o,m)
def rbox(loc,sc,m,rot=(0,0,0),sub=3):
    bpy.ops.mesh.primitive_cube_add(location=loc,rotation=rot); o=bpy.context.object; o.scale=sc
    bpy.ops.object.transform_apply(location=False,rotation=False,scale=True)
    md=o.modifiers.new("b","BEVEL"); md.width=min(sc)*.5; md.segments=6
    return fin(o,m)
def cyl(loc,r,d,m,rot=(0,0,0),v=64,bev=.3,smooth=True):
    bpy.ops.mesh.primitive_cylinder_add(vertices=v,radius=r,depth=d,location=loc,rotation=rot); o=bpy.context.object
    md=o.modifiers.new("b","BEVEL"); md.width=min(r,d)*bev; md.segments=4; md.limit_method="ANGLE"
    return fin(o,m,smooth)
def capsule(p1,p2,r,m):
    p1,p2=Vector(p1),Vector(p2); d=p2-p1
    o=cyl((p1+p2)/2,r,d.length,m,bev=0); o.rotation_euler=d.to_track_quat("Z","Y").to_euler()
    sphere(p1,(r,r,r),m); sphere(p2,(r,r,r),m); return o
def torus(loc,R,r,m,rot=(0,0,0),keep=None):
    bpy.ops.mesh.primitive_torus_add(major_radius=R,minor_radius=r,location=loc,rotation=rot,major_segments=96,minor_segments=24); o=bpy.context.object
    if keep: bpy.ops.object.transform_apply(location=False,rotation=True,scale=False); cut(o,keep)
    return fin(o,m)
def body(c):
    sh=SHELL(); acc=mat("acc",c,.3,coat=.5); objs0=set(bpy.data.objects)
    head=sphere((0,0,1.25),(0.92,0.82,0.8),sh)
    sphere((0,-0.34,1.2),(0.72,0.46,0.5),mat("screen",(.008,.009,.012),.55))            # inner screen
    sphere((0,-0.36,1.2),(0.8,0.52,0.56),mat("glass",(.3,.33,.38),.02,trans=1))         # glass dome
    for x in (-0.27,0.27): sphere((x,-0.785,1.25),(0.13,0.035,0.14),mat("eye",c,.4,emit=3.5))
    torus((0,-0.8,1.06),0.08,0.014,mat("eye",c,.4,emit=3.5),rot=(math.pi/2,0,0),keep=lambda v:v.z<0.0)
    for s in (-1,1):
        cyl((s*0.9,0,1.22),0.23,0.16,acc,rot=(0,math.pi/2,0)); cyl((s*0.97,0,1.22),0.13,0.05,GREY(),rot=(0,math.pi/2,0))
    cyl((0,0,0.56),0.19,0.22,GREY())
    sphere((0,0,0.2),(0.5,0.42,0.44),sh)
    torus((0,0,0.6),0.3,0.045,acc)
    cyl((0,-0.415,0.42),0.05,0.02,mat("led",c,.3,emit=4),rot=(math.pi/2,0,0))
    for s in (-1,1):
        sphere((s*0.47,-0.02,0.4),(0.1,0.1,0.1),GREY())
        capsule((s*0.47,-0.06,0.36),(s*0.26,-0.38,0.26),0.085,sh)
        sphere((s*0.22,-0.44,0.28),(0.11,0.1,0.11),GREY())
        sphere((s*0.2,-0.06,-0.2),(0.16,0.2,0.1),GREY(),keep=lambda v:v.z>=0)
    return [o for o in bpy.data.objects if o not in objs0]
HEAD={
"headset":lambda:[torus((0,0,1.25),0.99,0.06,INK(),rot=(math.pi/2,0,0),keep=lambda v:v.z>0.05)]+[cyl((s*0.99,0,1.22),0.28,0.2,INK(),rot=(0,math.pi/2,0)) for s in (-1,1)]+[capsule((-1.0,-0.12,1.05),(-0.55,-0.8,0.85),0.03,INK()),sphere((-0.52,-0.84,0.84),(0.065,0.065,0.065),INK())],
"hardhat":lambda:[sphere((0,0,1.68),(0.9,0.86,0.62),mat("yel",(1,.88,.22),.25,coat=.6),keep=lambda v:v.z>=0),cyl((0,0,1.71),1.02,0.06,mat("yel",(1,.88,.22),.25,coat=.6)),rbox((0,0,2.2),(0.08,0.62,0.1),mat("yel2",(1,.8,.15),.35,coat=.5))],
"cap":lambda:[sphere((0,0,1.68),(0.9,0.86,0.62),mat("navy",(.1,.15,.32),.5,coat=.2),keep=lambda v:v.z>=0),sphere((0,-0.62,1.74),(0.62,0.5,0.045),mat("navy",(.1,.15,.32),.5,coat=.2),keep=lambda v:v.y<0),sphere((0,0,2.3),(0.08,0.08,0.05),mat("capw",(.97,.97,.98),.55))],
"beanie":lambda:[sphere((0,0,1.6),(0.95,0.9,0.8),mat("knit",(.2,.21,.24),.85,knit=True),keep=lambda v:v.z>=0),torus((0,0,1.64),0.9,0.12,mat("knit2",(.26,.27,.3),.85,knit=True)),sphere((0,0,2.46),(0.2,0.2,0.2),mat("pom",(.97,.97,.97),.9))],
"antenna":lambda:[cyl((0,0,2.02),0.12,0.08,GREY()),cyl((0,0,2.2),0.03,0.36,INK()),sphere((0,0,2.42),(0.11,0.11,0.11),mat("bulb",(1,.85,.3),.3,emit=5))],
}
FACE={
"glasses":lambda:[torus((x,-0.86,1.25),0.18,0.028,GOLD(),rot=(math.pi/2,0,0)) for x in (-0.25,0.25)]+[capsule((-0.07,-0.87,1.29),(0.07,-0.87,1.29),0.02,GOLD())],
}
HAND={
"clipboard":lambda:[rbox((0,-0.53,0.36),(0.26,0.025,0.32),mat("board",(.55,.42,.3),.5)),rbox((0,-0.56,0.33),(0.22,0.01,0.26),mat("paper",(.98,.98,.97),.7)),rbox((0,-0.57,0.66),(0.1,0.03,0.05),METAL())]+[x for i in range(3) for x in (rbox((-0.1,-0.572,0.48-i*0.13),(0.035,0.006,0.035),mat("ok",(.15,.75,.4),.4)),rbox((0.05,-0.572,0.48-i*0.13),(0.11,0.006,0.012),mat("line",(.6,.62,.66),.5)))],
"magnifier":lambda:[torus((0.06,-0.6,0.5),0.15,0.032,INK(),rot=(math.pi/2,0,0)),cyl((0.06,-0.6,0.5),0.14,0.015,mat("lens",(.9,.97,1),.02,trans=1),rot=(math.pi/2,0,0)),capsule((-0.04,-0.58,0.37),(-0.16,-0.55,0.2),0.035,INK())],
"wrench":lambda:[capsule((-0.18,-0.55,0.18),(0.1,-0.58,0.5),0.04,METAL()),torus((0.14,-0.58,0.58),0.09,0.04,METAL(),rot=(math.pi/2,0,0),keep=lambda v:not(v.z>0.0 and abs(v.x)<0.05))],
"pencil":lambda:[pencil()],
}
def pencil():
    p1,p2=Vector((-0.2,-0.56,0.16)),Vector((0.16,-0.56,0.6)); d=(p2-p1).normalized()
    b=cyl((p1+p2)/2,0.05,(p2-p1).length,mat("pyel",(1,.78,.15),.35,coat=.3),v=6,bev=.1,smooth=False); b.rotation_euler=d.to_track_quat("Z","Y").to_euler()
    for t,r,dep,m in ((p2+d*0.03,0.052,0.06,METAL()),(p2+d*0.09,0.05,0.07,mat("eras",(1,.55,.6),.6))):
        o=cyl(t,r,dep,m,bev=.2); o.rotation_euler=d.to_track_quat("Z","Y").to_euler()
    bpy.ops.mesh.primitive_cone_add(vertices=6,radius1=0.05,depth=0.12,location=p1-d*0.06); c=bpy.context.object; c.rotation_euler=(-d).to_track_quat("Z","Y").to_euler(); fin(c,mat("wood",(.9,.74,.55),.6),False)
    return b
CH={"loa":("indigo","headset",None,None),"reviewer":("amber",None,"glasses","clipboard"),"researcher":("teal","antenna",None,"magnifier"),"ops":("orange","hardhat",None,"wrench"),"writer":("rose","beanie",None,"pencil"),"guide":("lime","cap",None,None)}
def render(path):
    bpy.context.scene.render.filepath=path; bpy.ops.render.render(write_still=True)
# The images below are arrays of straight-alpha sRGB, rows from the
# bottom up as Blender keeps them.
def load(path):
    i=bpy.data.images.load(path); i.colorspace_settings.name="Non-Color"; i.alpha_mode="STRAIGHT"
    x=np.empty(RES*RES*4,np.float32); i.pixels.foreach_get(x); return x.reshape(RES,RES,4)
def over(top,under):
    a=top[...,3:]; b=under[...,3:]*(1-a); al=a+b
    return np.concatenate([(top[...,:3]*a+under[...,:3]*b)/np.maximum(al,1e-6),al],-1)
def blur(img,sigma):
    r=int(4*sigma)+1; k=np.exp(-np.arange(-r,r+1)**2/(2*sigma**2)); k/=k.sum()
    for axis in (0,1): img=np.apply_along_axis(lambda v:np.convolve(v,k,"same"),axis,img)
    return img
# The body's floor shadow is drawn, not rendered: a blurred ellipse
# under the soles, measured in pixels of a 1024px canvas.
def floor_shadow():
    u=RES/1024; y,x=np.mgrid[0:RES,0:RES]+0.5; y=RES-y
    inside=sum((((x+dx-512*u)/(176*u))**2+((y+dy-916*u)/(26*u))**2<=1) for dx in (-.25,.25) for dy in (-.25,.25))/4
    img=np.empty((RES,RES,4),np.float32); img[...,:3]=(30/255,34/255,44/255); img[...,3]=blur(inside,14*u)*110/255
    return img
# Saves img at half the render's size as lossless WebP, averaging with
# the colour weighted by alpha.
def save(img,path):
    os.makedirs(os.path.dirname(path),exist_ok=True); n=RES//2
    pm=np.concatenate([img[...,:3]*img[...,3:],img[...,3:]],-1).reshape(n,2,n,2,4).mean((1,3))
    small=np.concatenate([pm[...,:3]/np.maximum(pm[...,3:],1e-6),pm[...,3:]],-1)
    i=bpy.data.images.new("out",n,n,alpha=True); i.colorspace_settings.name="Non-Color"; i.alpha_mode="STRAIGHT"
    i.pixels.foreach_set(np.clip(small,0,1).astype(np.float32).ravel())
    i.file_format="WEBP"; i.save(filepath=path,quality=100)
def go(name,f):
    if ONLY and not name.startswith(ONLY): return
    reset(); MATS.clear(); f()
for c in COL:
    def whole(c=c):
        body(COL[c]); render(f"{OUT}/body-{c}.png")
        save(over(load(f"{OUT}/body-{c}.png"),floor_shadow()),f"{OUT}/body/body-{c}.webp")
    go("body-"+c,whole)
for slot,P in (("head",HEAD),("face",FACE),("hand",HAND)):
    for k,fn in P.items():
        def part(slot=slot,k=k,fn=fn):
            b=body(COL["indigo"]); before=set(bpy.data.objects); fn(); parts=[o for o in bpy.data.objects if o not in before]
            for o in b: o.is_shadow_catcher=True
            for o in parts: o.visible_camera=False
            render(f"{OUT}/_sh-{slot}-{k}.png")
            for o in b: o.is_shadow_catcher=False; o.is_holdout=True
            for o in parts: o.visible_camera=True
            render(f"{OUT}/_pt-{slot}-{k}.png")
            save(over(load(f"{OUT}/_pt-{slot}-{k}.png"),load(f"{OUT}/_sh-{slot}-{k}.png")),f"{OUT}/parts/{slot}-{k}.webp")
        go(f"{slot}-{k}",part)
for n,(c,h,fc,t) in CH.items():
    go("char-"+n,lambda c=c,h=h,fc=fc,t=t,n=n:(body(COL[c]),h and HEAD[h](),fc and FACE[fc](),t and HAND[t](),render(f"{OUT}/char-{n}.png")))
