package io.github.antemeri.nozcast.settings

import com.google.zxing.BinaryBitmap
import com.google.zxing.RGBLuminanceSource
import com.google.zxing.common.HybridBinarizer
import com.google.zxing.qrcode.QRCodeReader
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Test

class ServerConnectionTest {
    private fun parsed(text: String) = parseServerUrl(text)?.display()

    @Test
    fun `ajoute https, ou http sur le reseau local`() {
        assertEquals("https://nozcast.example.com", parsed("nozcast.example.com"))
        assertEquals("http://10.0.0.5:8080", parsed("10.0.0.5:8080"))
        assertEquals("http://172.16.0.4", parsed("172.16.0.4"))
        assertEquals("https://172.32.0.4", parsed("172.32.0.4")) // adresse publique
    }

    @Test
    fun `respecte le protocole tape`() {
        assertEquals("https://10.0.0.5", parsed("https://10.0.0.5"))
        assertEquals("http://example.com", parsed("http://example.com"))
    }

    @Test
    fun `nettoie une adresse copiee du navigateur`() {
        assertEquals("https://nozcast.example.com", parsed("  https://nozcast.example.com/podcasts/3?a=b#c "))
    }

    @Test
    fun `refuse ce qui n'est pas une adresse`() {
        assertNull(parsed(""))
        assertNull(parsed("mon serveur"))
        assertNull(parsed("ftp://nozcast.example.com"))
    }

    @Test
    fun `le jeton n'apparait pas dans les journaux`() {
        val connection = ServerConnection(parseServerUrl("nozcast.example.com")!!, "noz_example")
        assertFalse("noz_example" in connection.toString())
    }

    @Test
    fun `lit un qr code de connexion valide et rejette les autres`() {
        val qr = "nozcast://connect?url=https%3A%2F%2Fnozcast.example.com%3A8443&token=noz_example"
        val conn = parseConnectionQr(qr)
        assertEquals("https://nozcast.example.com:8443", conn?.url?.display())
        assertEquals("noz_example", conn?.token)

        assertNull(parseConnectionQr("https://nozcast.example.com"))
        assertNull(parseConnectionQr("nozcast://other?url=https://nozcast.example.com&token=noz_example"))
        assertNull(parseConnectionQr("nozcast://connect?url=https://nozcast.example.com"))
        assertNull(parseConnectionQr("nozcast://connect?url=ftp://nozcast.example.com&token=noz_example"))
        assertNull(parseConnectionQr("nozcast://connect?url=https://nozcast.example.com&token=bad%20token"))
    }

    @Test
    fun `decode un vrai qr code genere par le serveur Go avec ZXing`() {
        val samples = listOf(
            // Version 6 (41x41)
            "nozcast://connect?url=https%3A%2F%2Fnozcast.example.com&token=noz_example_token_12345678901234567890" to
                "#######..##.#.#.#.###..#..#.#####.#######|#.....#..#.##..#..#.##..#.###.#.#.#.....#|#.###.#.#....##....#.##....##...#.#.###.#|#.###.#.###.#.###.##...#.#.#.###..#.###.#|#.###.#.###..#..#..#####.##.##..#.#.###.#|#.....#.###.#.#.#....##..#####....#.....#|#######.#.#.#.#.#.#.#.#.#.#.#.#.#.#######|........#.###.....#.###........#.........|#.#####..#..#..###.##.#..###.##...#####..|#..##...##.........##.##....#.##.######.#|#..#..#.##...#.##....#.....#.#.....#..##.|#...#...##..#.###....#.#..#.#.##...#.#...|####..#.#####.######..##.##.##.###.#..##.|..####.##..#.##.#.#.##.####..###..#.##.##|#.#..##.#.....#....#.##.#..###...#.###...|.##.#..#..#######..####.#.....#....##...#|##.#..#.##....#.##.#.#######.#.##....##.#|.####....##.#.#..#######....#.##..#######|#.#...##....#..###..##..#.###.#..#.#.#.#.|###....###.##....#####..#.#.#.#####.#...#|..#.#####..#.#..#..#.#..##...####..#..##.|#..##...#.#####...####.#..#.##.#.#..#..##|##...##..####...........#.##.#..###.#.#..|.#.....##..#.##.#.#..#.#..#.....#.###..#.|###.#.#.....##..##....##.##..#..#....##..|#.##....##..###.##.###.##...####.######.#|....#.###..##.####..##..##.###......####.|.#.##..#.#####.#..#.###...#.#.#.######..#|#...###......###.#.##.#..##.##..##...##.#|#.####.#####.######....##.#..###..#.#..##|#.#####..#...#..##..#.#....#.#..##.####..|#...#..###..##.#..#..###..#....##.#.##..#|#.#.###..#####.#......#..#####..#####..#.|........#..#.#.#...##.##...##...#...##..#|#######...#....##.#...#..###..###.#.#.#..|#.....#.###...###...#..........##...##.#.|#.###.#.#.#..###..#.######..###.########.|#.###.#.#.#######..##..##.#.#..#.......##|#.###.#.#...####.#..###.##.#####..#####..|#.....#..#.#.#..#.#.##....#.#...#......#.|#######.#####.##.####....##..#...##..##..",
            // Version 9 (53x53, avec bits d'information de version)
            "nozcast://connect?url=https%3A%2F%2Fnozcast.example.com%3A8443&token=noz_example_very_long_token_123456789012345678901234567890123456789012345678901234567890" to
                "#######....#..#..#..#...#...#.#....########...#######|#.....#...##..#.#.###..###.#.#.#..###...#.##..#.....#|#.###.#.#.######.#.#.##.#....#.##.#####.#..#..#.###.#|#.###.#.##....#..#.#.#.#.#.##..#....#.##..#.#.#.###.#|#.###.#.#.#..#####..###.#######..#.###.#.##...#.###.#|#.....#.##.###.##..#..#.#...####.##.#.#..##...#.....#|#######.#.#.#.#.#.#.#.#.#.#.#.#.#.#.#.#.#.#.#.#######|........##..###..##.#..##...###...##.##..#.#.........|#.#####..#..#.##.###...##########.#.#....#.##.#####..|#.##...##.#...#.#..#.##.#...#.#.#..###....#....######|#....###...##.####.#####.###.#.##.#...###..#..#.#.#..|.#####..#.#.#.#.######..##..#.####.########.##.#.#.##|.#..#.#.###...###....#.#...#.##..#.####..###....#.#.#|..##.......#..........#######.#..#.#.#.#.###.....##.#|.#.######.##.#.........#.##..###..###.##.#.#..#.####.|####.#.#.###.......#.#..##.#.##.#.#..#.###.#..##.#.#.|......#.#.#.##...#...#....#...##.#####...#..#...#.###|...#...####.#....###..##.#..####..##...#####...##...#|##..####.....#..###.#.#.#..#.#.#.#.#.##.##..#.###.##.|#.##.#.#......##..#.#####....#####.#...#..###........|###.#.#.#.#.#.....#...#..##...#..#####.#..#.########.|.#.......###..#.####.#..#..#..#....#...#..#..#.##.#..|..##..##..#..###..##....#...##..####.#.#.#..#.#.##...|.###.#..#.###.#..#.##..#...###.##...##..###.##.....##|#.#.#####.#.##.#.##..#..######.#...#.#.#.#.##########|##..#...#..##.##..#...###...#.#..#...#..#.###...#####|#####.#.##.###........###.#.##..#.##..##.#..#.#.###..|##.##...#..#.##.#....####...####...#.#..##..#...##.##|#..########...##...#...######....#..##...#.########..|.#####....##....##..#######.#.##....#..####.#.#######|...##.#.........###..##.###.##...##...##....##.#.##..|.##.#...#..#..#....#...##.##.#.###...##.#..#..#.##...|#...#.###.#.#.###..#.#...###.......##.....#..#...##.#|#....#.########.#####.###..###.###...#...##...####..#|.##..###.#...####.###...#...#.#...##..#.#..#...#.#.#.|#.......#..#####.#.....#.#.#..#.##...#.######.#.##..#|####.######..#.###.#.#..#..##.##...##.#......#.#.##..|....#..####..#......#.##..##.#####.#....###.#.#.#...#|.....###..#.......#..#....#.##..#...###.#..#...#####.|##.##.....#...###..##....##...###.##.##.#.##..#.#..#.|#.#.#.#.#.#....#.#.###...#.###...#..#.##.##..#.#.###.|#.###...#.##.##..#.....##.#...##.#..###...#.##..#...#|##.#####.#.....#..#.#....#.##.....###..###..#...#....|.##.....#...###.###..##..#.#..#.##.##...#..#.####...#|...#..##.#..#####.####..########..#.####..#.#######.#|........##..###.##.#..###...#.##...###.##.#.#...#.##.|#######..#..###.##.##.#.#.#.##.###..####.#..#.#.#.#..|#.....#.#...#.#.####.##.#...###...##.##.#.###...##.##|#.###.#.#####.##..###.#.######.##.#.#.#..#..#####.##.|#.###.#.#.######.#####.##...#.#.#..#.#...####.....#..|#.###.#.#....##....#.#..####.#.######.#.......###.###|#.....#..##.##.#..#.##.#......####...####.#..#..##.#.|#######.####..#.#.#####.##.#.##..######..###..#...#..",
        )
        val reader = QRCodeReader()
        for ((expectedUri, matrix) in samples) {
            val rows = matrix.split('|')
            val n = rows.size
            val quiet = 4
            val scale = 4
            val side = (n + quiet * 2) * scale
            val pixels = IntArray(side * side) { 0xFFFFFFFF.toInt() }
            for (r in 0 until n) {
                for (c in 0 until n) {
                    if (rows[r][c] == '#') {
                        for (dy in 0 until scale) {
                            for (dx in 0 until scale) {
                                val y = (r + quiet) * scale + dy
                                val x = (c + quiet) * scale + dx
                                pixels[y * side + x] = 0xFF000000.toInt()
                            }
                        }
                    }
                }
            }
            val bitmap = BinaryBitmap(HybridBinarizer(RGBLuminanceSource(side, side, pixels)))
            val decoded = reader.decode(bitmap).text
            assertEquals(expectedUri, decoded)
            val parsed = parseConnectionQr(decoded)
            assertEquals(expectedUri.contains("8443"), parsed?.url?.port == 8443)
        }
    }
}
