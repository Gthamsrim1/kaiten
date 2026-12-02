# micro

_2026-12-02T14:41Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.4.0_

```
pkg: github.com/Gthamsrim1/kaiten/internal/chunk
BenchmarkSplit64KB-16              	    2050	    529153 ns/op	 123.85 MB/s	   89474 B/op	     107 allocs/op
BenchmarkSplit1MB-16               	     132	   9879553 ns/op	 106.14 MB/s	 1386058 B/op	    1631 allocs/op
BenchmarkSplit10MB-16              	      10	 100869086 ns/op	 103.95 MB/s	16667520 B/op	   15952 allocs/op
BenchmarkSplit100MB-16             	       2	 806706072 ns/op	 129.98 MB/s	172746020 B/op	  160445 allocs/op
BenchmarkSplit1MBRandom-16         	     133	   9188732 ns/op	 114.12 MB/s	 1382244 B/op	    1599 allocs/op
BenchmarkSplit1MBRepeated-16       	     133	   8398225 ns/op	 124.86 MB/s	 1222849 B/op	    1036 allocs/op
BenchmarkSplit1MBZeroes-16         	     130	   9139658 ns/op	 114.73 MB/s	 2050241 B/op	    4112 allocs/op
BenchmarkSplit1MBAlternating-16    	     139	   8957764 ns/op	 117.06 MB/s	 1222849 B/op	    1036 allocs/op
BenchmarkSplit1MBSequential-16     	     141	   8371702 ns/op	 125.25 MB/s	 1222850 B/op	    1036 allocs/op
BenchmarkStream16MB-16             	      16	  67018791 ns/op	 250.34 MB/s	 1310978 B/op	       2 allocs/op
BenchmarkBuzhashRoll-16            	286346700	         4.452 ns/op	 224.62 MB/s	       0 B/op	       0 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/chunk	21.619s
pkg: github.com/Gthamsrim1/kaiten/internal/cas
BenchmarkPutCompressible-16    	   11100	    106967 ns/op	 612.67 MB/s	     675 B/op	       5 allocs/op
BenchmarkPutRandom-16          	     807	   1624701 ns/op	  40.34 MB/s	  150117 B/op	      32 allocs/op
BenchmarkPutDuplicate-16       	   17718	     68835 ns/op	 952.08 MB/s	     624 B/op	       5 allocs/op
BenchmarkReadAtCached-16       	  368424	      3693 ns/op	17748.10 MB/s	      12 B/op	       0 allocs/op
BenchmarkReadAtFromDisk-16     	   16596	     72592 ns/op	 902.79 MB/s	     884 B/op	      11 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/cas	13.667s
pkg: github.com/Gthamsrim1/kaiten/internal/layer
BenchmarkFromTar-16          	       9	 117352896 ns/op	 176.71 MB/s	22667564 B/op	   28556 allocs/op
BenchmarkMerge5x5000-16      	     152	   7899990 ns/op	 3128213 B/op	   54136 allocs/op
BenchmarkSaveLoad20000-16    	     106	  10990201 ns/op	 6424971 B/op	   20905 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/layer	5.645s
pkg: github.com/Gthamsrim1/kaiten/internal/content
BenchmarkMemoryRead-16             	12225920	        90.93 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryWrite-16            	 7411221	       164.1 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryWriteAppend-16      	 6888871	       246.0 ns/op	     341 B/op	       0 allocs/op
BenchmarkMemorySize-16             	45574150	        24.56 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryReadParallel-16     	 4628468	       280.3 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryWriteParallel-16    	 6857197	       156.4 ns/op	       0 B/op	       0 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/content	8.451s
pkg: github.com/Gthamsrim1/kaiten/internal/tree
BenchmarkCreateFile-16            	  917388	      1319 ns/op	     666 B/op	       5 allocs/op
BenchmarkCreateDirectory-16       	  980485	      1295 ns/op	     657 B/op	       4 allocs/op
BenchmarkDeleteFile-16            	 4126044	       382.0 ns/op	       0 B/op	       0 allocs/op
BenchmarkLookup_10-16             	 8183174	       148.1 ns/op	       0 B/op	       0 allocs/op
BenchmarkLookup_1000-16           	 9139396	       129.7 ns/op	       0 B/op	       0 allocs/op
BenchmarkLookup_10000-16          	 8848766	       131.6 ns/op	       0 B/op	       0 allocs/op
BenchmarkReaddir_10-16            	 1990980	       616.7 ns/op	     448 B/op	       2 allocs/op
BenchmarkReaddir_1000-16          	   24482	     46725 ns/op	   40992 B/op	       2 allocs/op
BenchmarkReaddir_10000-16         	    2145	    555435 ns/op	  401440 B/op	       2 allocs/op
BenchmarkCreateFileParallel-16    	  642838	      1752 ns/op	     658 B/op	       5 allocs/op
BenchmarkRename-16                	 1742508	       859.0 ns/op	     138 B/op	       4 allocs/op
BenchmarkRenameMove-16            	 2965495	       428.9 ns/op	      32 B/op	       2 allocs/op
BenchmarkFileRead-16              	 5202250	       229.1 ns/op	      24 B/op	       1 allocs/op
BenchmarkFileWrite-16             	 3891349	       296.4 ns/op	      64 B/op	       2 allocs/op
BenchmarkFileGetattr-16           	34286796	        31.59 ns/op	       0 B/op	       0 allocs/op
BenchmarkFileAppendPattern-16     	 4438969	       273.7 ns/op	     134 B/op	       2 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/tree	38.405s
pkg: github.com/Gthamsrim1/kaiten/internal/node
BenchmarkGetNode-16    	1000000000	         0.2728 ns/op	       0 B/op	       0 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/node	0.309s
```
