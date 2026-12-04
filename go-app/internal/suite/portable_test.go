package suite
import("context";"encoding/json";"os";"path/filepath";"strings";"testing")
func TestPortableRoundTrip(t *testing.T){
 p,e:=Portable(ProfileID);if e!=nil{t.Fatal(e)};b,e:=EncodePortable(p);if e!=nil{t.Fatal(e)}
 for _,secret:=range []string{"Token","/home/","password","Before","Content","pacman -"}{if strings.Contains(string(b),secret){t.Fatal(secret)}}
 got,e:=DecodePortable(b);if e!=nil||got.Profile!=ProfileID{t.Fatal(got,e)}
 for _,bad:=range []string{strings.Replace(string(b),"\"schema\": 1","\"schema\": 2",1),strings.Replace(string(b),"\"schema\": 1","\"schema\": 1, \"schema\": 1",1),strings.Replace(string(b),"\"schema\": 1","\"schema\": 1, \"token\": \"bad\"",1),strings.Replace(string(b),".config/i3/config","/etc/passwd",1),strings.Replace(string(b),"\"services\": []","\"services\": null",1),string(b)+"{}",strings.Repeat(" ",maxPortableSize+1)}{if _,e:=DecodePortable([]byte(bad));e==nil{t.Fatal("accepted invalid profile")}}
 p.Packages=append(p.Packages,"evil");raw,_:=json.Marshal(p);if _,e=DecodePortable(raw);e==nil{t.Fatal("accepted altered packages")}
}
func TestPortableFileAndLocalReview(t *testing.T){
 s:=fixture(t);p,_:=Portable(ProfileID);path:=filepath.Join(s.Home,"profile.json");if e:=WritePortable(path,p);e!=nil{t.Fatal(e)}
 if e:=WritePortable(path,p);e==nil{t.Fatal("overwrite")}
 link:=filepath.Join(s.Home,"link.json");if e:=os.Symlink(path,link);e!=nil{t.Fatal(e)}
 if _,e:=ReadPortable(link);e==nil{t.Fatal("symlink import")}
 got,e:=ReadPortable(path);if e!=nil{t.Fatal(e)}
 ctx:=context.Background();first,e:=ReviewPortable(ctx,s,got);if e!=nil{t.Fatal(e)}
 if _,e=os.Stat(s.State);!os.IsNotExist(e){t.Fatal("preview wrote state")}
 target,_:=s.target();if e=os.MkdirAll(filepath.Dir(target),0700);e!=nil{t.Fatal(e)};if e=os.WriteFile(target,[]byte("destination secret"),0600);e!=nil{t.Fatal(e)}
 second,e:=ReviewPortable(ctx,s,got);if e!=nil||first.Token==second.Token||second.Before==first.Before{t.Fatal("not replanned",e)}
 p.Compatible=[]string{"ubuntu"};if _,e=ReviewPortable(ctx,s,p);e==nil{t.Fatal("invalid review")}
}
