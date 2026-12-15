"""Validate the arm64 bundle ad hoc page and resource hashes."""
from pathlib import Path
import hashlib,struct,plistlib
base=Path('build/Frameport.app/Contents')
f=base/'MacOS/Frameport'
b=bytearray(f.read_bytes())
assert b[:8]==bytes.fromhex('cffaedfe0c000001')
off=32
for _ in range(struct.unpack_from('<I',b,16)[0]):
    cmd,n=struct.unpack_from('<II',b,off)
    if cmd==29: pos,length=struct.unpack_from('<II',b,off+8)
    off+=n
def u(i):return struct.unpack_from('>I',b,i)[0]
assert u(pos)==0xfade0cc0
blobs={u(i):pos+u(i+4) for i in range(pos+12,pos+12+8*u(pos+8),8)}
cd=blobs[0]
assert u(cd+12)&2 and u(cd+32)==pos and b[cd+36:cd+38]==bytes([32,2])
def check(i,data):
    start=cd+u(cd+16)+i*32
    assert b[start:start+32]==hashlib.sha256(data).digest(),i
step=1<<b[cd+39]
assert u(cd+28)==(pos+step-1)//step
for i in range(u(cd+28)):check(i,b[i*step:min((i+1)*step,pos)])
check(-1,(base/'Info.plist').read_bytes())
check(-2,b[blobs[2]:blobs[2]+u(blobs[2]+4)])
resource=(base/'_CodeSignature/CodeResources').read_bytes()
check(-3,resource)
for path,entry in plistlib.loads(resource)['files2'].items():
    assert hashlib.sha256((base/path).read_bytes()).digest()==entry['hash2']
print('Verified',u(cd+28),'pages, plist, requirements and resources')
