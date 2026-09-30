# Go Module Component Licenses

This file packages module-level copyright notices, complete license texts, and
required patent or attribution notices for the 31 external Go modules in the
current `go list -deps ./...` source-tree closure. Nineteen are in the root M1
production closure, the backup artifact helper adds two modules to that union,
and ten are legacy-source-only dependencies, as identified in
`THIRD_PARTY_NOTICES.md`. Identical license bodies are reproduced once after
the component-specific notices that use them. Source files retain any
additional file-level copyright notices.

## MIT Components

The following components are distributed under the MIT License text below:

- `github.com/cespare/xxhash/v2` v2.1.2: Copyright (c) 2016 Caleb Spare.
- `github.com/dgryski/go-rendezvous` v0.0.0-20200823014737-9f7001d12a5f: Copyright (c) 2017-2020 Damian Gryski <damian@gryski.com>.
- `github.com/gabriel-vasile/mimetype` v1.4.3: Copyright (c) 2018-2020 Gabriel Vasile.
- `github.com/gin-contrib/sessions` v1.0.0: Copyright (c) 2016 Gin-Gonic.
- `github.com/gin-contrib/sse` v0.1.0: Copyright (c) 2014 Manuel Martínez-Almeida.
- `github.com/gin-gonic/gin` v1.9.1: Copyright (c) 2014 Manuel Martínez-Almeida.
- `github.com/go-playground/locales` v0.14.1: Copyright (c) 2016 Go Playground.
- `github.com/go-playground/universal-translator` v0.18.1: Copyright (c) 2016 Go Playground.
- `github.com/go-playground/validator/v10` v10.19.0: Copyright (c) 2015 Dean Karn.
- `github.com/leodido/go-urn` v1.4.0: Copyright (c) 2018 Leonardo Di Donato.
- `github.com/mattn/go-isatty` v0.0.20: Copyright (c) Yasuhiro MATSUMOTO <mattn.jp@gmail.com>.
- `github.com/mattn/go-sqlite3` v1.14.24: Copyright (c) 2014 Yasuhiro Matsumoto.
- `github.com/jinzhu/gorm` v1.9.16: Copyright (c) 2013-NOW Jinzhu <wosmvp@gmail.com>.
- `github.com/jinzhu/inflection` v1.0.0: Copyright (c) 2015 - Jinzhu.
- `github.com/pelletier/go-toml/v2` v2.2.0: Copyright (c) 2021-2023 Thomas Pelletier.
- `github.com/ugorji/go/codec` v1.2.12: Copyright (c) 2012-2020 Ugorji Nwoke. All rights reserved.

### MIT License

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.

## BSD-3-Clause Components

The following components are distributed under the BSD-3-Clause text below:

- `filippo.io/edwards25519` v1.1.1: Copyright (c) 2009 The Go Authors. All rights reserved.
- `github.com/google/uuid` v1.3.0: Copyright (c) 2009,2014 Google Inc. All rights reserved.
- `github.com/gorilla/context` v1.1.2: Copyright (c) 2012-2023 The Gorilla web toolkit authors. All rights reserved.
- `github.com/gorilla/securecookie` v1.1.2: Copyright (c) 2023 The Gorilla Authors. All rights reserved.
- `github.com/gorilla/sessions` v1.2.2: Copyright (c) 2023 The Gorilla Authors. All rights reserved.
- `google.golang.org/protobuf` v1.33.0: Copyright (c) 2018 The Go Authors. All rights reserved.

### BSD-3-Clause License

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are met:

* Redistributions of source code must retain the above copyright notice, this
  list of conditions and the following disclaimer.
* Redistributions in binary form must reproduce the above copyright notice,
  this list of conditions and the following disclaimer in the documentation
  and/or other materials provided with the distribution.
* Neither the name of Google Inc. nor the names of its contributors may be
  used to endorse or promote products derived from this software without
  specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS"
AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE
IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT OWNER OR CONTRIBUTORS BE LIABLE FOR
ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES
(INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES;
LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON
ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE OF THIS
SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.

## filippo.io/age v1.3.1

Copyright 2019 The age Authors
Copyright 2019 Google LLC
Copyright 2022 Filippo Valsorda

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are met:

* Redistributions of source code must retain the above copyright notice, this
  list of conditions and the following disclaimer.
* Redistributions in binary form must reproduce the above copyright notice,
  this list of conditions and the following disclaimer in the documentation
  and/or other materials provided with the distribution.
* Neither the name of the age project nor the names of its contributors may be
  used to endorse or promote products derived from this software without
  specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS"
AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE
IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT OWNER OR CONTRIBUTORS BE LIABLE FOR
ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES
(INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES;
LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON
ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE OF THIS
SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.

## LLC BSD-3-Clause Components

The fixed license files for `filippo.io/hpke` v0.4.0,
`golang.org/x/crypto` v0.53.0, `golang.org/x/image` v0.40.0, `golang.org/x/net` v0.56.0,
`golang.org/x/sys` v0.46.0, and `golang.org/x/text` v0.39.0 are byte-identical
and have SHA-256
`911f8f5782931320f5b8d1160a76365b83aea6447ee6c04fa6d5591467db9dad`.

Copyright 2009 The Go Authors.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are
met:

* Redistributions of source code must retain the above copyright notice,
  this list of conditions and the following disclaimer.
* Redistributions in binary form must reproduce the above copyright notice,
  this list of conditions and the following disclaimer in the documentation
  and/or other materials provided with the distribution.
* Neither the name of Google LLC nor the names of its contributors may be used
  to endorse or promote products derived from this software without specific
  prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS"
AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE
IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT OWNER OR CONTRIBUTORS BE LIABLE FOR
ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES
(INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES;
LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON
ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE OF THIS
SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.

## BSD-2-Clause Component

`github.com/go-redis/redis/v8` v8.11.5 is distributed under the following
license:

Copyright (c) 2013 The github.com/go-redis/redis Authors.
All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are met:

* Redistributions of source code must retain the above copyright notice, this
  list of conditions and the following disclaimer.
* Redistributions in binary form must reproduce the above copyright notice,
  this list of conditions and the following disclaimer in the documentation
  and/or other materials provided with the distribution.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS"
AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE
IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT OWNER OR CONTRIBUTORS BE LIABLE FOR
ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES
(INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES;
LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON
ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE OF THIS
SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.

## Go Module Patent Notice

This patent grant accompanies `golang.org/x/crypto` v0.53.0,
`golang.org/x/image` v0.40.0,
`golang.org/x/net` v0.56.0,
`golang.org/x/sys` v0.46.0, `golang.org/x/text` v0.39.0, and
`google.golang.org/protobuf` v1.33.0.

Additional IP Rights Grant (Patents)

"This implementation" means the copyrightable works distributed by Google as
part of the Go project.

Google hereby grants to You a perpetual, worldwide, non-exclusive, no-charge,
royalty-free, irrevocable (except as stated in this section) patent license to
make, have made, use, offer to sell, sell, import, transfer and otherwise run,
modify and propagate the contents of this implementation of Go, where such
license applies only to those patent claims, both currently owned or
controlled by Google and acquired in the future, licensable by Google that are
necessarily infringed by this implementation of Go. This grant does not
include claims that would be infringed only as a consequence of further
modification of this implementation. If you or your agent or exclusive
licensee institute or order or agree to the institution of patent litigation
against any entity (including a cross-claim or counterclaim in a lawsuit)
alleging that this implementation of Go or any code incorporated within this
implementation of Go constitutes direct or contributory patent infringement,
or inducement of patent infringement, then any patent rights granted to you
under this License for this implementation of Go shall terminate as of the
date such litigation is filed.

## github.com/go-sql-driver/mysql v1.8.1

This component is distributed under Mozilla Public License Version 2.0. The
complete license text is in `LICENSE-MPL-2.0.md`. Compiled source files carry
the following notices:

- Copyright 2012 The Go-MySQL-Driver Authors. All rights reserved.
- Copyright 2013 The Go-MySQL-Driver Authors. All rights reserved.
- Copyright 2014 The Go-MySQL-Driver Authors. All rights reserved.
- Copyright 2016 The Go-MySQL-Driver Authors. All rights reserved.
- Copyright 2017 The Go-MySQL-Driver Authors. All rights reserved.
- Copyright 2018 The Go-MySQL-Driver Authors. All rights reserved.
- Copyright 2019 The Go-MySQL-Driver Authors. All rights reserved.
- Copyright 2022 The Go-MySQL-Driver Authors. All rights reserved.

## gopkg.in/yaml.v3 v3.0.1

This project is covered by two different licenses: MIT and Apache.

The following files were ported to Go from C files of libyaml and remain under
their original MIT license, with the additional copyright starting in 2011
when the project was ported:

`apic.go`, `emitterc.go`, `parserc.go`, `readerc.go`, `scannerc.go`,
`writerc.go`, `yamlh.go`, and `yamlprivateh.go`.

Copyright (c) 2006-2010 Kirill Simonov
Copyright (c) 2006-2011 Kirill Simonov

These files use the complete MIT License text reproduced above.

All remaining project files are covered by Apache License Version 2.0:

Copyright (c) 2011-2019 Canonical Ltd

The complete Apache License Version 2.0 text is in
`LICENSE-APACHE-2.0-DOMPURIFY.md`.

The upstream `NOTICE` file states:

Copyright 2011-2016 Canonical Ltd.

Licensed under the Apache License, Version 2.0 (the "License"); you may not use
this file except in compliance with the License. You may obtain a copy of the
License at http://www.apache.org/licenses/LICENSE-2.0.

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS, WITHOUT
WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied. See the
License for the specific language governing permissions and limitations under
the License.

## SQLite Public-Domain Code

`github.com/mattn/go-sqlite3` v1.14.24 includes the SQLite 3.46.1 amalgamation.
Module source files also carry these copyright notices:

- Copyright (C) 2018 G.J.R. Timmer <gjr.timmer@gmail.com>.
- Copyright (C) 2018 segment.com <friends@segment.com>.
- Copyright (C) 2019 G.J.R. Timmer <gjr.timmer@gmail.com>.
- Copyright (C) 2019 Yasuhiro Matsumoto <mattn.jp@gmail.com>.
- Copyright (C) 2022 Yasuhiro Matsumoto <mattn.jp@gmail.com>.
- Copyright 2011 The Go Authors. All rights reserved.

The SQLite authors have dedicated SQLite code and documentation to the public
domain. The amalgamation carries this non-binding blessing in place of a
license notice:

May you do good and not evil.
May you find forgiveness for yourself and forgive others.
May you share freely, never taking more than you give.

The upstream public-domain statement is available at
`https://sqlite.org/copyright.html`.
