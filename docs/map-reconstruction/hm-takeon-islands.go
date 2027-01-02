//go:build ignore

// Historical standalone regeneration example; run explicitly with its pinned TakeOn toolchain.
package main
import(
 "encoding/json"
 "fmt"
 "math"
 "os"
 "github.com/Signal-K/takeon-go"
)
type Spec struct {Key string; Body string; Seed int64; MaxHeight int; Terrain string}
var specs=[]Spec{
 {"gale","mars",4212,32,`{"roughness":0.82,"craters":16,"iceCaps":0.08}`},
 {"polar","mars",1610,32,`{"roughness":0.68,"craters":4,"iceCaps":1,"noise":{"type":"perlin","frequency":0.03,"octaves":4,"fractal":"ridged","warp":7}}`},
 {"sharp","mars",1616,40,`{"roughness":0.95,"craters":1,"iceCaps":0.02,"noise":{"type":"perlin","frequency":0.025,"octaves":5,"fractal":"ridged","warp":10}}`},
 {"phobos","bennu",21,0,`{"roughness":0.9,"craters":5,"irregular":true}`},
 {"deimos","ironrock",22,0,`{"roughness":0.58,"craters":8,"irregular":true}`},
 {"moon","moon",1969,0,`{}`},
}
type Island struct{
 Key string `json:"key"`
 Body string `json:"body"`
 Seed int64 `json:"seed"`
 Size int `json:"size"`
 MaxHeight int `json:"maxHeight"`
 Height []float64 `json:"height"`
 RawHeight []int `json:"rawHeight"`
 Material []int `json:"material"`
 Mask []bool `json:"mask"`
 Config takeon.TerrainDef `json:"config"`
 Min int `json:"minRawHeight"`
 Max int `json:"maxRawHeight"`
}
type Pack struct {
 Revision string `json:"revision"`
 Resolution int `json:"resolution"`
 Islands []Island `json:"islands"`
}
func build() Pack{
 p:=Pack{"takeon-main-5feacbc3d8caeec077ce6b0483dca82f2659932d (engine 0.3.0, source-equivalent regeneration, not original solar.1 bytes)",17,[]Island{}}
 for _,s:=range specs{
   base,err:=takeon.GetBody(s.Body);if err!=nil{panic(err)}
   body:=*base
   // Apply only exact documented old manifest region overrides to canonical body.
   if err=json.Unmarshal([]byte(s.Terrain),&body.Terrain);err!=nil{panic(err)}
   if s.MaxHeight>0{body.MaxHeight=s.MaxHeight}
   world,err:=takeon.GenerateTerrain(&body,s.Seed);if err!=nil{panic(err)}
   a:=Island{Key:s.Key,Body:s.Body,Seed:s.Seed,Size:body.Size,MaxHeight:body.MaxHeight,Config:body.Terrain,Min:999,Max:-1}
   for y:=0;y<p.Resolution;y++{for x:=0;x<p.Resolution;x++{
     // Terrain sample grid covers the original square; irregular asteroid voids
     // remain explicit, not fabricated from neighboring cells.
     u:=int(math.Round(float64(x)*float64(world.Size-1)/float64(p.Resolution-1)))
     v:=int(math.Round(float64(y)*float64(world.Size-1)/float64(p.Resolution-1)))
     h:=world.Height(u,v);m:=world.SurfaceMaterial(u,v)
     a.RawHeight=append(a.RawHeight,h);a.Material=append(a.Material,m);a.Mask=append(a.Mask,h>=0)
     if h>=0{if h<a.Min{a.Min=h};if h>a.Max{a.Max=h}}
   }}
   if a.Min>=a.Max{panic(fmt.Sprintf("flat/invalid %s",s.Key))}
   for _,h:=range a.RawHeight{
     norm:=0.0;if h>=0{norm=math.Round(float64(h-a.Min)/float64(a.Max-a.Min)*100000)/100000}
     a.Height=append(a.Height,norm)
   }
   p.Islands=append(p.Islands,a)
 }
 return p
}
func main(){enc:=json.NewEncoder(os.Stdout);enc.SetEscapeHTML(false);if err:=enc.Encode(build());err!=nil{panic(err)}}
