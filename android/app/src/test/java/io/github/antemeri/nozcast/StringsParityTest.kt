package io.github.antemeri.nozcast

import org.junit.Assert.assertEquals
import org.junit.Test
import java.io.File
import javax.xml.parsers.DocumentBuilderFactory

class StringsParityTest {
    @Test
    fun frenchAndEnglishResourcesMatch() {
        val resDir = File("src/main/res")
        val fr = keysIn(File(resDir, "values"))
        val en = keysIn(File(resDir, "values-en"))
        val missingInEn = (fr - en).sorted()
        val extraInEn = (en - fr).sorted()
        assertEquals("Missing keys in values-en", emptyList<String>(), missingInEn)
        assertEquals("Extra keys in values-en", emptyList<String>(), extraInEn)
    }

    private fun keysIn(dir: File): Set<String> {
        val out = mutableSetOf<String>()
        val factory = DocumentBuilderFactory.newInstance()
        dir.listFiles { f -> f.name.startsWith("strings") && f.name.endsWith(".xml") }
            .orEmpty()
            .forEach { file ->
                val doc = factory.newDocumentBuilder().parse(file)
                for (tag in listOf("string", "plurals")) {
                    val nodes = doc.getElementsByTagName(tag)
                    for (i in 0 until nodes.length) {
                        val node = nodes.item(i)
                        val attrs = node.attributes
                        val translatable = attrs.getNamedItem("translatable")?.nodeValue
                        if (translatable == "false") continue
                        val name = attrs.getNamedItem("name")?.nodeValue ?: continue
                        out += "$tag:$name"
                    }
                }
            }
        return out
    }
}
