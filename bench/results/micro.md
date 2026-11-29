# micro

_2026-11-29T16:18Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

```
pkg: github.com/Gthamsrim1/kaiten/internal/chunk
BenchmarkSplit64KB-16              	    1708	    798781 ns/op	  82.05 MB/s	   89664 B/op	     109 allocs/op
BenchmarkSplit1MB-16               	     120	  12562845 ns/op	  83.47 MB/s	 1382562 B/op	    1621 allocs/op
BenchmarkSplit10MB-16              	       7	 215943829 ns/op	  48.56 MB/s	16671424 B/op	   16093 allocs/op
BenchmarkSplit100MB-16             	       2	1038698534 ns/op	 100.95 MB/s	172747072 B/op	  160327 allocs/op
BenchmarkSplit1MBRandom-16         	     100	  10590064 ns/op	  99.02 MB/s	 1383841 B/op	    1609 allocs/op
BenchmarkSplit1MBRepeated-16       	     100	  11154776 ns/op	  94.00 MB/s	 1222848 B/op	    1036 allocs/op
BenchmarkSplit1MBZeroes-16         	     100	  10586418 ns/op	  99.05 MB/s	 2050245 B/op	    4112 allocs/op
BenchmarkSplit1MBAlternating-16    	     100	  10403118 ns/op	 100.79 MB/s	 1222850 B/op	    1036 allocs/op
BenchmarkSplit1MBSequential-16     	     100	  12044544 ns/op	  87.06 MB/s	 1222850 B/op	    1036 allocs/op
BenchmarkStream16MB-16             	      14	  78313447 ns/op	 214.23 MB/s	 1498249 B/op	       2 allocs/op
BenchmarkBuzhashRoll-16            	258628534	         4.502 ns/op	 222.13 MB/s	       0 B/op	       0 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/chunk	19.656s
pkg: github.com/Gthamsrim1/kaiten/internal/cas
BenchmarkPutCompressible-16    	   13092	     87957 ns/op	 745.09 MB/s	     667 B/op	       5 allocs/op
BenchmarkPutRandom-16          	    4237	    244390 ns/op	 268.16 MB/s	  150017 B/op	      31 allocs/op
BenchmarkPutDuplicate-16       	   15340	     84339 ns/op	 777.05 MB/s	     624 B/op	       5 allocs/op
BenchmarkReadAtCached-16       	  274486	      4867 ns/op	13465.61 MB/s	      16 B/op	       0 allocs/op
BenchmarkReadAtFromDisk-16     	   13804	     98470 ns/op	 665.54 MB/s	     856 B/op	      11 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/cas	11.080s
pkg: github.com/Gthamsrim1/kaiten/internal/layer
BenchmarkFromTar-16          	       9	 113357059 ns/op	 182.94 MB/s	21292041 B/op	   28537 allocs/op
BenchmarkMerge5x5000-16      	     141	   8384187 ns/op	 3130066 B/op	   54174 allocs/op
BenchmarkSaveLoad20000-16    	     106	  11335179 ns/op	 6376505 B/op	   20895 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/layer	8.663s
pkg: github.com/Gthamsrim1/kaiten/internal/content
BenchmarkMemoryRead-16             	10817017	       104.2 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryWrite-16            	 7572552	       209.0 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryWriteAppend-16      	 3896710	       363.0 ns/op	     385 B/op	       0 allocs/op
BenchmarkMemorySize-16             	39245829	        29.41 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryReadParallel-16     	 4821272	       250.2 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryWriteParallel-16    	 7219326	       167.3 ns/op	       0 B/op	       0 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/content	10.534s
pkg: github.com/Gthamsrim1/kaiten/internal/tree
BenchmarkCreateFile-16            	  885657	      2244 ns/op	     635 B/op	       5 allocs/op
BenchmarkCreateDirectory-16       	  812122	      1669 ns/op	     591 B/op	       4 allocs/op
BenchmarkDeleteFile-16            	 3642243	       444.6 ns/op	       0 B/op	       0 allocs/op
BenchmarkLookup_10-16             	 7353284	       159.0 ns/op	       0 B/op	       0 allocs/op
BenchmarkLookup_1000-16           	 7904281	       152.1 ns/op	       0 B/op	       0 allocs/op
BenchmarkLookup_10000-16          	 7442948	       201.2 ns/op	       0 B/op	       0 allocs/op
BenchmarkReaddir_10-16            	 1873090	       681.5 ns/op	     448 B/op	       2 allocs/op
BenchmarkReaddir_1000-16          	   25297	     47602 ns/op	   40992 B/op	       2 allocs/op
BenchmarkReaddir_10000-16         	    1838	    636791 ns/op	  401440 B/op	       2 allocs/op
BenchmarkCreateFileParallel-16    	  637615	      2172 ns/op	     659 B/op	       5 allocs/op
BenchmarkRename-16                	 1434661	      1062 ns/op	      73 B/op	       4 allocs/op
BenchmarkRenameMove-16            	 2560257	       455.4 ns/op	      32 B/op	       2 allocs/op
BenchmarkFileRead-16              	 5190103	       259.4 ns/op	      24 B/op	       1 allocs/op
BenchmarkFileWrite-16             	 2927888	       360.8 ns/op	      64 B/op	       2 allocs/op
BenchmarkFileGetattr-16           	29427714	        35.90 ns/op	       0 B/op	       0 allocs/op
BenchmarkFileAppendPattern-16     	 4190511	       312.0 ns/op	     139 B/op	       2 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/tree	42.083s
pkg: github.com/Gthamsrim1/kaiten/internal/node
BenchmarkGetNode-16    	1000000000	         0.2870 ns/op	       0 B/op	       0 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/node	0.329s
```
