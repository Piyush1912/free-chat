import sqlite3,sys,time,os,random
schema=open('internal/database/schema.sql').read()
extra=sys.argv[2] if len(sys.argv)>2 else ''
path=sys.argv[1]
if os.path.exists(path): os.remove(path)
c=sqlite3.connect(path,isolation_level=None); c.executescript(schema); c.execute('pragma foreign_keys=on'); c.execute('pragma journal_mode=wal')
c.executescript(extra)
N=200000
c.execute('begin')
c.executemany("insert into users(id,kind,name,name_key,gender,age) values(?,?,?,?,?,?)",((i,'guest','g%d'%i,'g%d'%i,'male',30) for i in range(1,N+1)))
c.executemany("insert into media(id,owner_id,file_key,sha256,width,height,bytes) values(?,?,?,?,1,1,1)",((i,i,'k%d'%i,b'x') for i in range(1,50001)))
c.execute("update users set photo_media_id=id where id<=20000")
c.executemany("insert into mod_actions(actor_id,action,target_user_id) values(?,?,?)",((150000+i%10,'kick',random.randint(1,N)) for i in range(50000)))
c.executemany("insert into reports(reporter_id,target_type,target_id,target_user_id,reason,evidence) values(?,'user',?,?,'spam','{}')",((i,i,random.randint(1,N)) for i in range(1,20001)))
c.execute('commit')
def timed(name,sql):
    c.execute('begin'); t=time.perf_counter(); c.execute(sql); d=time.perf_counter()-t; c.execute('rollback'); print(f"{name}: {d*1000:.0f} ms")
timed("delete 2,000 guests","delete from users where id between 100001 and 102000")
timed("delete 2,000 photos","delete from media where id between 30001 and 32000")
