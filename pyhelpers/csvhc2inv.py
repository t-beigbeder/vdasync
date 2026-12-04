import csv
import pathlib
import sys


def _usage():
    # python csvhc2inv.py <csv_file> <hash_file> <inv_file> <prefix> FullFilePath LastModified SizeMB 1000000
    sys.stderr.write(
        "usage: csvhc2inv.py <csv_file> <hash_file> <inv_file> <prefix> <colRelPath> <colLastModified> <colSize> <size_mul>\n"
    )
    sys.exit(-1)


def _hload(hfn):
    res = {}
    with open(hfn) as hfd:
        for line in hfd:
            cols = line.split()
            if len(cols) != 2:
                raise Exception(f"bad line in {hfn} file: {line}")
            res[cols[1]] = cols[0]
    return res


def _c_ix(header, crp, clm, csz):
    rpx, lmx, szx = -1, -1, -1
    ix = 0
    for col in header:
        if col == crp:
            rpx = ix
        elif col == clm:
            lmx = ix
        elif col == csz:
            szx = ix
        ix += 1
    if rpx == -1:
        raise Exception(f"no col for relPath {crp} in header {header}")
    if lmx == -1:
        raise Exception(f"no col for lastMod {clm} in header {header}")
    if szx == -1:
        raise Exception(f"no col for size {csz} in header {header}")
    return rpx, lmx, szx


def _to_inv(hs, crd, ifd, pfx, crp, clm, csz, szm, ext):
    cols_read = False
    rp_ix, lm_ix, sz_ix = -1, -1, -1
    for line in crd:
        if not cols_read:
            cols_read = True
            rp_ix, lm_ix, sz_ix = _c_ix(line, crp, clm, csz)
            ifd.write(f"relPath,isDir,size,mTime,isSymLink,symLinkTarget,{ext}\n")
            continue
        rel_path = line[rp_ix]
        if rel_path.startswith(pfx):
            rel_path = rel_path[len(pfx):]
        lm = "T".join(line[lm_ix].split()) + "Z"
        # RFC3339: 2026-12-04T06:35:28Z
        hc = hs.get(rel_path, "")
        ifd.write(
            f"{rel_path},0,{int(float(line[sz_ix])*int(szm))},{lm},0,,{hc}\n")
        sys.stderr.write(f"read {line} {rp_ix} {lm_ix}\n")


def main():
    if len(sys.argv) != 9:
        _usage()
    cfn, hfn, ifn, pfx, crp, clm, csz, szm = sys.argv[1:]
    hs = _hload(hfn)
    ext = pathlib.Path(hfn).suffix
    if len(ext):
        ext = ext[1:]
    with open(cfn) as cfd:
        crd = csv.reader(cfd)
        with open(ifn, "w") as ifd:
            _to_inv(hs, crd, ifd, pfx, crp, clm, csz, szm, ext)

    sys.stderr.write(f"here {hs}\n")


if __name__ == "__main__":
    main()
