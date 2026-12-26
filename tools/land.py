"""Rebuild the offline map bands from the Natural Earth data bundled with QGIS.

Run with Python 3, NumPy and GDAL from the repository root:
    python3 tools/land.py /usr/share/qgis/resources/data/world_map.gpkg
"""
from pathlib import Path
import sys

import numpy as np
from osgeo import gdal, ogr

ogr.UseExceptions()
gdal.UseExceptions()
world = ogr.Open(sys.argv[1])
countries = world.GetLayerByName("countries")
# Rasterize in longitude/latitude. Each row describes land between pairs of
# column boundaries. Keeping the runs lets each renderer choose its dot pitch.
width, height = 1440, 240
raster = gdal.GetDriverByName("MEM").Create("", width, height, 1, gdal.GDT_Byte)
raster.SetGeoTransform((-180, 360/width, 0, 90, 0, -180/height))
raster.SetProjection(countries.GetSpatialRef().ExportToWkt())
gdal.RasterizeLayer(raster, [1], countries, burn_values=[1])
with Path("frontend/earth.js").open("w", encoding="utf-8") as output:
    output.write("// Natural Earth via QGIS. Regenerate with tools/land.py.\n")
    output.write("// North to south, each pair spans [start, end) quarter-degrees east of 180 W.\n")
    output.write("const landBands=[\n")
    for row in raster.ReadAsArray():
        edges = np.flatnonzero(np.diff(row, prepend=0, append=0))
        output.write("[" + ",".join(map(str, edges)) + "],\n")
    output.write("]\n")
