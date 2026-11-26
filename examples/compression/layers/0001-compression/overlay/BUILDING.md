# Build pigz with the imported zlib

From the projection root, use a C compiler and Make to build the static library, then link pigz against it.

```sh
(cd vendor/zlib && ./configure --static && make libz.a)
make
./pigz --version
```

`ZLIB-VERSION.txt` records the version found in the imported header.
