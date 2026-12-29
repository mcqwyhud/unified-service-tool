package configupdate

import (
 "archive/zip"
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net/http"
 "net/url"
 "os"
 "path"
 "path/filepath"
 "strings"
 "time"

 "github.com/mcqwyhud/unified-service-tool/internal/providerconfig"
)

const repo="mcqwyhud/unified-service-tool"
const maxArchive=int64(128<<20)
const maxExpanded=int64(256<<20)

// Update synchronizes official provider directories from the latest published source release.
func Update(ctx context.Context, configDir string)(string,[]string,error){
 configDir=strings.TrimSpace(configDir);if configDir==""{return "",nil,errors.New("provider configuration directory is required")}
 target:=filepath.Join(configDir,"providers");if err:=os.MkdirAll(target,0700);err!=nil{return "",nil,err}
 work,err:=os.MkdirTemp(filepath.Dir(target),".ust-config-update-*");if err!=nil{return "",nil,err};defer os.RemoveAll(work)
 client:=&http.Client{Timeout:2*time.Minute}
 req,err:=http.NewRequestWithContext(ctx,http.MethodGet,"https://api.github.com/repos/"+repo+"/releases/latest",nil);if err!=nil{return "",nil,err}
 req.Header.Set("Accept","application/vnd.github+json");req.Header.Set("X-GitHub-Api-Version","2022-11-28")
 resp,err:=client.Do(req);if err!=nil{return "",nil,fmt.Errorf("query latest UST release: %w",err)}
 if resp.StatusCode!=200{resp.Body.Close();return "",nil,fmt.Errorf("query latest UST release: HTTP %d",resp.StatusCode)}
 meta,err:=io.ReadAll(io.LimitReader(resp.Body,(1<<20)+1));resp.Body.Close();if err!=nil{return "",nil,err};if len(meta)>1<<20{return "",nil,errors.New("release metadata too large")}
 var release struct{Tag string `json:"tag_name"`};if err=json.Unmarshal(meta,&release);err!=nil{return "",nil,err}
 if release.Tag==""||strings.ContainsAny(release.Tag,"/\\"){return "",nil,errors.New("invalid release tag")}
 archiveURL:="https://api.github.com/repos/"+repo+"/zipball/"+url.PathEscape(release.Tag)
 req,err=http.NewRequestWithContext(ctx,http.MethodGet,archiveURL,nil);if err!=nil{return "",nil,err}
 req.Header.Set("Accept","application/vnd.github+json");req.Header.Set("X-GitHub-Api-Version","2022-11-28")
 resp,err=client.Do(req);if err!=nil{return "",nil,fmt.Errorf("download release configuration: %w",err)}
 if resp.StatusCode!=200{resp.Body.Close();return "",nil,fmt.Errorf("download release configuration: HTTP %d",resp.StatusCode)}
 data,err:=io.ReadAll(io.LimitReader(resp.Body,maxArchive+1));resp.Body.Close();if err!=nil{return "",nil,err};if len(data)==0||int64(len(data))>maxArchive{return "",nil,errors.New("release archive empty or larger than 128 MiB")}
 zr,err:=zip.NewReader(bytes.NewReader(data),int64(len(data)));if err!=nil{return "",nil,err};if len(zr.File)>20000{return "",nil,errors.New("release archive contains too many entries")}
 sourceConfig:=filepath.Join(work,"config");sourceProviders:=filepath.Join(sourceConfig,"providers");if err=os.MkdirAll(sourceProviders,0700);err!=nil{return "",nil,err}
 var expanded int64
 for _,f:=range zr.File{
  rel,include,e:=providerArchivePath(f.Name,f.FileInfo().IsDir());if e!=nil{return "",nil,e};if !include{continue}
  if f.Mode()&os.ModeSymlink!=0{return "",nil,fmt.Errorf("archive symlink not allowed: %s",f.Name)}
  dst:=filepath.Join(sourceProviders,filepath.FromSlash(rel))
  if f.FileInfo().IsDir(){if err=os.MkdirAll(dst,0700);err!=nil{return "",nil,err};continue}
  ext:=strings.ToLower(filepath.Ext(rel));if ext!=".yaml"&&ext!=".json"&&ext!=".md"{continue}
  if err=os.MkdirAll(filepath.Dir(dst),0700);err!=nil{return "",nil,err}
  in,e:=f.Open();if e!=nil{return "",nil,e};out,e:=os.OpenFile(dst,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600);if e!=nil{in.Close();return "",nil,e}
  n,ce:=io.Copy(out,io.LimitReader(in,maxExpanded-expanded+1));ie:=in.Close();oe:=out.Close();if ce!=nil{return "",nil,ce};if ie!=nil{return "",nil,ie};if oe!=nil{return "",nil,oe}
  expanded+=n;if expanded>maxExpanded{return "",nil,errors.New("expanded configuration exceeds 256 MiB")}
 }
 configs,err:=providerconfig.LoadDirectory(sourceConfig);if err!=nil{return "",nil,fmt.Errorf("official configuration validation failed: %w",err)}
 if len(configs)==0{return "",nil,errors.New("release contains no provider configurations")}
 names:=make([]string,0,len(configs));for _,c:=range configs{names=append(names,c.Provider.ID)}
 if err=syncDirectories(sourceProviders,target);err!=nil{return "",nil,err}
 return release.Tag,names,nil
}

// providerArchivePath returns a path relative to config/providers in a GitHub ZIP archive.
// The config/providers/ directory entry itself is a container, not a provider.
func providerArchivePath(archiveName string,isDir bool)(string,bool,error){
 parts:=strings.Split(strings.TrimPrefix(archiveName,"./"),"/");at:=-1
 for i:=0;i+2<len(parts);i++{if parts[i]=="config"&&parts[i+1]=="providers"{at=i+2;break}}
 if at<0||at>=len(parts){return "",false,nil}
 name:=parts[at]
 if name==""&&isDir&&at==len(parts)-1{return "",false,nil}
 if name==""||name=="."||name==".."||strings.ContainsAny(name,"\\:"){return "",false,fmt.Errorf("unsafe provider directory %q",name)}
 rel:=path.Join(parts[at:]...)
 if rel=="."||path.IsAbs(rel)||strings.HasPrefix(rel,"../"){return "",false,fmt.Errorf("unsafe archive path %q",archiveName)}
 return rel,true,nil
}

type swap struct{name,target,stage,backup string;had,installed bool}
func syncDirectories(source,target string)error{
 entries,err:=os.ReadDir(source);if err!=nil{return err};swaps:=make([]swap,0,len(entries))
 defer func(){for _,s:=range swaps{_ = os.RemoveAll(s.stage)}}()
 for _,e:=range entries{if !e.IsDir(){continue};name:=e.Name();if name=="."||name==".."||strings.ContainsAny(name,"/\\:"){return fmt.Errorf("invalid provider directory %q",name)}
  stage,err:=os.MkdirTemp(target,".ust-stage-*");if err!=nil{return err};if err=os.Remove(stage);err!=nil{return err}
  if err=copyTree(filepath.Join(source,name),stage);err!=nil{_ = os.RemoveAll(stage);return fmt.Errorf("stage provider %s: %w",name,err)}
  swaps=append(swaps,swap{name:name,target:filepath.Join(target,name),stage:stage,backup:stage+".backup"})
 }
 if len(swaps)==0{return errors.New("no official provider directories found")}
 rollback:=func(){for i:=len(swaps)-1;i>=0;i--{s:=&swaps[i];if s.installed{_ = os.RemoveAll(s.target)};if s.had{_ = os.Rename(s.backup,s.target)}}}
 for i:=range swaps{s:=&swaps[i];if _,e:=os.Stat(s.target);e==nil{if e=os.Rename(s.target,s.backup);e!=nil{rollback();return e};s.had=true}else if !os.IsNotExist(e){rollback();return e}
  if e:=os.Rename(s.stage,s.target);e!=nil{if s.had{_ = os.Rename(s.backup,s.target);s.had=false};rollback();return fmt.Errorf("replace provider %s: %w",s.name,e)};s.installed=true
 }
 for _,s:=range swaps{if s.had{if err=os.RemoveAll(s.backup);err!=nil{return fmt.Errorf("updated configuration but failed to remove backup for %s: %w",s.name,err)}}};return nil
}
func copyTree(src,dst string)error{return filepath.WalkDir(src,func(p string,d os.DirEntry,e error)error{
 if e!=nil{return e};rel,e:=filepath.Rel(src,p);if e!=nil{return e};to:=dst;if rel!="."{to=filepath.Join(dst,rel)}
 info,e:=d.Info();if e!=nil{return e};if info.Mode()&os.ModeSymlink!=0{return fmt.Errorf("symlink not allowed: %s",p)}
 if d.IsDir(){return os.MkdirAll(to,0700)};if !info.Mode().IsRegular(){return fmt.Errorf("non-regular file: %s",p)}
 if e=os.MkdirAll(filepath.Dir(to),0700);e!=nil{return e};in,e:=os.Open(p);if e!=nil{return e};out,e:=os.OpenFile(to,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600);if e!=nil{in.Close();return e}
 _,ce:=io.Copy(out,in);ie:=in.Close();oe:=out.Close();if ce!=nil{return ce};if ie!=nil{return ie};return oe
})}
