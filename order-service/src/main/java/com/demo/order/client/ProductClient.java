package com.demo.order.client;

import com.demo.order.dto.ProductDto;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.http.MediaType;
import org.springframework.stereotype.Component;
import org.springframework.web.client.RestClient;

import java.util.Map;

@Component
public class ProductClient {

    private final RestClient client;

    public ProductClient(RestClient.Builder builder,
                         @Value("${services.product.base-url}") String baseUrl) {
        this.client = builder.baseUrl(baseUrl).build();
    }

    public ProductDto getProduct(Long productId) {
        return client.get()
                .uri("/products/{id}", productId)
                .retrieve()
                .body(ProductDto.class);
    }

    public ProductDto reserveStock(Long productId, int quantity) {
        return client.post()
                .uri("/products/{id}/reserve", productId)
                .contentType(MediaType.APPLICATION_JSON)
                .body(Map.of("quantity", quantity))
                .retrieve()
                .body(ProductDto.class);
    }
}
