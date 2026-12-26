import json,re,sys,os,subprocess,urllib.request,difflib,unicodedata,time
G="https://huggingface.co/linkstar612/polyvox-whisper-ggml/resolve/main/ggml-oddadmix-ar-turbo-q8_0.bin"
N="https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-large-v3-turbo-q5_0.bin"
def sh(*a): subprocess.run(a,check=True)
def get(u,f):
    if not os.path.exists(f): sh("curl","-sSfL","--retry","4","-o",f,u)
def rows(conf,n):
    b=f"https://huggingface.co/datasets/google/fleurs/resolve/main/data/{conf}/"
    get(b+"test.tsv",conf+".tsv"); get(b+"audio/test.tar.gz",conf+".tgz"); sh("tar","-xzf",conf+".tgz","--one-top-level="+conf)
    P={f:os.path.join(d,f) for d,_,fs in os.walk(conf) for f in fs}; out=[];seen=set()
    for l in open(conf+".tsv",encoding="utf-8"):
        c=l.rstrip("\n").split("\t")
        if c[0] in seen or c[1] not in P: continue
        seen.add(c[0]); out.append((P[c[1]],c[2]))
        if len(out)==n: break
    return out
def norm(s):
    s="".join(c for c in s.lower() if not unicodedata.combining(c) and c!="ـ")
    for a,b in (("أ","ا"),("إ","ا"),("آ","ا"),("ى","ي"),("ة","ه")): s=s.replace(a,b)
    return "".join(c for c in s if c.isalnum())
get(G,"g.bin"); get(N,"n.bin")
def build(conf,n):
    refs=[];t=0;ls=[]
    for i,r in enumerate(rows(conf,n)):
        f=f"{conf}{i}"
        sh("ffmpeg","-v","error","-y","-i",r[0],"-af","loudnorm=I=-20,apad=pad_dur=1","-ar","16000","-ac","1",f+".wav")
        d=float(subprocess.check_output(["ffprobe","-v","error","-show_entries","format=duration","-of","csv=p=0",f+".wav"]))
        refs.append((t,t+d,r[1])); t+=d; ls.append(f"file '{f}.wav'\n")
    open("l.txt","w").writelines(ls); sh("ffmpeg","-v","error","-y","-f","concat","-i","l.txt",conf+".wav"); return refs
def run(model,wav,lang,refs,tag):
    sh("./w/build/bin/whisper-cli","-m",model,"-f",wav,"-l",lang,"-ojf","-of","out","-ml","42","-sow","-sns","-t","4","-np")
    j=json.loads(open("out.json","rb").read().decode("latin-1"))
    W=[]
    for k,s in enumerate(j["transcription"]):
        cur=None
        for t in s["tokens"]:
            x=t["text"]
            if x.startswith("[_") or x.startswith("<|") or not x: continue
            if cur is None or x.startswith(" "): cur=[t["offsets"]["from"]/1000,"",[],k]; W.append(cur)
            cur[1]+=x; cur[2].append(t["p"])
    out=[]
    for w in W: w[1]=w[1].encode("latin-1").decode("utf-8","replace").strip()
    W=[w for w in W if norm(w[1])]
    for a,b,ref in refs:
        rw=[x for x in map(norm,ref.replace("-"," ").split()) if x]; hw=[w for w in W if a-.4<=w[0]<b-.4]
        ok=set()
        for m in difflib.SequenceMatcher(None,rw,[norm(w[1]) for w in hw],False).get_matching_blocks(): ok|=set(range(m.b,m.b+m.size))
        for i,w in enumerate(hw):
            near=i in ok or any(difflib.SequenceMatcher(None,norm(w[1]),r).ratio()>=.75 for r in rw)
            g=1
            for p in w[2]: g*=max(p,1e-6)
            out.append(dict(ok=i in ok,near=near,w=w[1],min=min(w[2]),mean=sum(w[2])/len(w[2]),geo=g**(1/len(w[2])),line=w[3]))
    n=sum(len(r.split()) for _,_,r in refs)
    print(f"\n== {tag}: ref {n} words, wrote {len(out)}, right {sum(o['ok'] for o in out)}, close {sum(o['near'] for o in out)}")
    for key in ("min","mean","geo"):
        print(key," ".join(f"<{th}: right-lost {sum(o['near'] and o[key]<th for o in out)}, wrong-caught {sum(not o['near'] and o[key]<th for o in out)}/{sum(not o['near'] for o in out)};" for th in (.2,.3,.4,.5,.6,.7)))
    L={}
    for o in out: L.setdefault(o["line"],[]).append(o)
    for th in (.5,.6,.65,.7,.75,.8):
        dr=[l for l in L.values() if sum(o["mean"] for o in l)/len(l)<th]
        print(f"line mean<{th}: dropped {len(dr)}/{len(L)} lines, right words lost {sum(o['near'] for l in dr for o in l)}, wrong gone {sum(not o['near'] for l in dr for o in l)}")
    print(" | ".join(f"{o['w']}{'' if o['near'] else '✗'}{o['mean']:.2f}" for o in out[:70]))
ar=build("ar_eg",18); en=build("en_us",10)
for snr,g in (("noisy",.18),("very",.45)):
    sh("ffmpeg","-v","error","-y","-i","ar_eg.wav","-f","lavfi","-i",f"anoisesrc=c=pink:a={g}:r=16000","-filter_complex","[0][1]amix=2:duration=first:normalize=0","-ac","1",snr+".wav")
for m,mn in (("g.bin","gulf"),("n.bin","normal")):
    for w in ("ar_eg","noisy","very"): run(m,w+".wav","ar",ar,mn+" "+w)
run("n.bin","en_us.wav","en",en,"normal en")
