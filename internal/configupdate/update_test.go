package configupdate

import("os";"path/filepath";"testing")
func TestSyncDirectoriesReplacesOfficialAndPreservesCustom(t *testing.T){
 root:=t.TempDir();src:=filepath.Join(root,"src");dst:=filepath.Join(root,"dst")
 for _,p:=range []string{filepath.Join(src,"official"),filepath.Join(dst,"official"),filepath.Join(dst,"custom")}{if e:=os.MkdirAll(p,0700);e!=nil{t.Fatal(e)}}
 write:=func(p,s string){t.Helper();if e:=os.WriteFile(p,[]byte(s),0600);e!=nil{t.Fatal(e)}}
 write(filepath.Join(src,"official","provider.yaml"),"new");write(filepath.Join(dst,"official","provider.yaml"),"old");write(filepath.Join(dst,"official","local.yaml"),"local edit");write(filepath.Join(dst,"custom","provider.yaml"),"custom")
 if e:=syncDirectories(src,dst);e!=nil{t.Fatal(e)}
 b,e:=os.ReadFile(filepath.Join(dst,"official","provider.yaml"));if e!=nil||string(b)!="new"{t.Fatalf("official not replaced: %q %v",b,e)}
 if _,e=os.Stat(filepath.Join(dst,"official","local.yaml"));!os.IsNotExist(e){t.Fatal("same-name official directory should be replaced")}
 b,e=os.ReadFile(filepath.Join(dst,"custom","provider.yaml"));if e!=nil||string(b)!="custom"{t.Fatalf("custom changed: %q %v",b,e)}
}
func TestSyncDirectoriesRejectsEmptySource(t *testing.T){r:=t.TempDir();s:=filepath.Join(r,"s");d:=filepath.Join(r,"d");if e:=os.MkdirAll(s,0700);e!=nil{t.Fatal(e)};if e:=os.MkdirAll(d,0700);e!=nil{t.Fatal(e)};if e:=syncDirectories(s,d);e==nil{t.Fatal("expected empty source error")}}

func TestProviderArchivePathSkipsProvidersRootDirectory(t *testing.T) {
 rel, include, err := providerArchivePath("owner-repo-tag/config/providers/", true)
 if err != nil { t.Fatal(err) }
 if include || rel != "" { t.Fatalf("root providers directory should be skipped, got rel=%q include=%v", rel, include) }
}
func TestProviderArchivePathKeepsProviderDirectory(t *testing.T) {
 rel, include, err := providerArchivePath("owner-repo-tag/config/providers/OnesProxy静态住宅/", true)
 if err != nil { t.Fatal(err) }
 if !include || rel != "OnesProxy静态住宅" { t.Fatalf("unexpected provider path: rel=%q include=%v", rel, include) }
}

func TestProviderArchivePathSupportsStandaloneConfigRelease(t *testing.T) {
 rel, include, err := providerArchivePath("providers/", true)
 if err != nil { t.Fatal(err) }
 if include || rel != "" { t.Fatalf("providers root should be skipped, got rel=%q include=%v", rel, include) }
 rel, include, err = providerArchivePath("providers/OnesProxy动态住宅/provider.yaml", false)
 if err != nil { t.Fatal(err) }
 if !include || rel != "OnesProxy动态住宅/provider.yaml" { t.Fatalf("unexpected standalone archive path: rel=%q include=%v", rel, include) }
}
